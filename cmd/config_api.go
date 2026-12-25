package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
	"github.com/suho-han/one-click-ai-tools/internal/update"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type configToolStatus struct {
	Name       string `json:"name"`
	BinaryName string `json:"binary_name"`
	Enabled    bool   `json:"enabled"`
	CanUpdate  bool   `json:"can_update"`
	// Installed version, filled only by snapshots that probed for it
	// (`config list --json --probe-versions`); empty means not installed.
	Version string `json:"version,omitempty"`
}

type configAccountSnapshot struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Home     string `json:"home"`
}

// configScheduleSnapshot reports the platform scheduler's persisted state for
// one oct-managed task. Interval is empty when the task is disabled or the
// interval cannot be recovered from the platform (hand-edited schedules,
// Windows schtasks); Hour is only meaningful for weekly/daily.
type configScheduleSnapshot struct {
	Enabled  bool   `json:"enabled"`
	Interval string `json:"interval"`
	Hour     int    `json:"hour"`
	// Problem says why an enabled job looks broken, and what to do about it.
	Problem string `json:"-"`
}

type configSnapshot struct {
	ConfigFile             string                  `json:"config_file"`
	MenubarTitleMode       string                  `json:"menubar_title_mode"`
	MenubarRefreshInterval string                  `json:"menubar_refresh_interval"`
	SessionRefreshEnabled  bool                    `json:"session_refresh_enabled"`
	SessionRefreshInterval string                  `json:"session_refresh_interval"`
	SessionRefreshHour     int                     `json:"session_refresh_hour"`
	SessionRefreshProblem  string                  `json:"session_refresh_problem,omitempty"`
	AgentUpdateProblem     string                  `json:"agent_update_problem,omitempty"`
	TelemetryEnabled       bool                    `json:"telemetry_enabled"`
	AgentUpdateSchedule    configScheduleSnapshot  `json:"agent_update_schedule"`
	AgentOrder             []string                `json:"agent_order"`
	Tools                  []configToolStatus      `json:"tools"`
	Alert                  configAlertSnapshot     `json:"alert"`
	Accounts               []configAccountSnapshot `json:"accounts"`
}

type configAlertSnapshot struct {
	Enabled          bool                  `json:"enabled"`
	ThresholdPercent float64               `json:"threshold_percent"`
	CooldownMinutes  int                   `json:"cooldown_minutes"`
	QuietUntil       string                `json:"quiet_until"`
	Thresholds       configAlertThresholds `json:"thresholds"`
}

type configAlertThresholds struct {
	Default   float64 `json:"default"`
	FiveHours float64 `json:"5h"`
	SevenDays float64 `json:"7d"`
	Monthly   float64 `json:"1m"`
}

// configScheduleUpdatePayload carries the settings UI's desired agent-update
// schedule. A nil payload leaves the platform scheduler untouched.
type configScheduleUpdatePayload struct {
	Enabled  *bool  `json:"enabled"`
	Interval string `json:"interval"`
	Hour     *int   `json:"hour"`
}

type configUpdatePayload struct {
	MenubarRefreshInterval *string                      `json:"menubar_refresh_interval"`
	EnabledTools           []string                     `json:"enabled_tools"`
	MenubarTitleMode       string                       `json:"menubar_title_mode"`
	SessionRefreshEnabled  *bool                        `json:"session_refresh_enabled"`
	SessionRefreshInterval string                       `json:"session_refresh_interval"`
	SessionRefreshHour     *int                         `json:"session_refresh_hour"`
	TelemetryEnabled       *bool                        `json:"telemetry_enabled"`
	AgentUpdateSchedule    *configScheduleUpdatePayload `json:"agent_update_schedule"`
	AgentOrder             []string                     `json:"agent_order"`
	Alert                  *configAlertUpdatePayload    `json:"alert"`
	Accounts               *[]configAccountPayload      `json:"accounts"`
}

type configAccountPayload struct {
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Home     string `json:"home"`
}

type configAlertUpdatePayload struct {
	Enabled          *bool                        `json:"enabled"`
	ThresholdPercent *float64                     `json:"threshold_percent"`
	CooldownMinutes  *int                         `json:"cooldown_minutes"`
	QuietUntil       *string                      `json:"quiet_until"`
	Thresholds       *configAlertThresholdPayload `json:"thresholds"`
}

type configAlertThresholdPayload struct {
	Default   *float64 `json:"default"`
	FiveHours *float64 `json:"5h"`
	SevenDays *float64 `json:"7d"`
	Monthly   *float64 `json:"1m"`
}

type configAlertUpdate struct {
	Enabled          *bool
	ThresholdPercent *float64
	CooldownMinutes  *int
	QuietUntil       *string
	Thresholds       *configAlertThresholdUpdate
}

type configAlertThresholdUpdate struct {
	Default   *float64
	FiveHours *float64
	SevenDays *float64
	Monthly   *float64
}

func parseConfigUpdatePayload(raw string) (configUpdatePayload, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return configUpdatePayload{}, fmt.Errorf("missing --payload payload")
	}
	var payload configUpdatePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return configUpdatePayload{}, fmt.Errorf("invalid config update json: %w", err)
	}
	return payload, nil
}

// snapshotToolOrder resolves the agent_order and enabled_tools config values
// into the snapshot's ordered entries. agent_order entries come first (raw
// values may carry several comma-joined names), then the whole catalog when
// enabled_tools selects all or none, then any enabled_tools entry agent_order missed.
// A settings save round-trips this list, so a dropped entry would silently
// shrink the effective enabled set — every source must surface.
func snapshotToolOrder(rawOrder, enabledTools []string) (agentOrder []string, tools []configToolStatus) {
	orderedTools := update.GetOrderedTools(rawOrder)
	toolByBinary := make(map[string]update.Tool, len(orderedTools))
	for _, tool := range orderedTools {
		toolByBinary[tool.BinaryName] = tool
	}

	order := make([]string, 0, len(orderedTools))
	statuses := make([]configToolStatus, 0, len(orderedTools))
	seen := map[string]bool{}
	appendTool := func(tool update.Tool) {
		if seen[tool.BinaryName] {
			return
		}
		seen[tool.BinaryName] = true
		order = append(order, tool.BinaryName)
		statuses = append(statuses, configToolStatus{
			Name:       tool.Name,
			BinaryName: tool.BinaryName,
			Enabled:    configToolEnabled(enabledTools, tool),
			CanUpdate:  true,
		})
	}
	appendStandalone := func(p usage.Provider) {
		if seen[p.Name] {
			return
		}
		seen[p.Name] = true
		order = append(order, p.Name)
		statuses = append(statuses, configToolStatus{
			Name:       p.Name,
			BinaryName: p.Name,
			Enabled:    standaloneProviderEnabled(enabledTools, rawOrder, p),
		})
	}
	lookup := func(part string) {
		if p, ok := usage.LookupStandalone(part); ok {
			appendStandalone(p)
			return
		}
		if tool, ok := toolByBinary[update.NormalizeToolName(part)]; ok {
			appendTool(tool)
		}
	}

	// Walk the requested order first so installable tools and standalone
	// usage providers appear exactly where the user put them.
	for _, part := range splitConfigEntries(rawOrder) {
		lookup(part)
	}
	// With every tool or none enabled, the list names no tool, so the whole
	// catalog must surface for the settings UI to choose from.
	if update.AllToolsEnabled(enabledTools) || len(splitConfigEntries(enabledTools)) == 0 {
		for _, tool := range orderedTools {
			appendTool(tool)
		}
	}
	for _, part := range splitConfigEntries(enabledTools) {
		lookup(part)
	}
	return order, statuses
}

// snapshotAccounts lists the account entries the settings UI can edit.
// Reserved key/env accounts are omitted: those credential fields are never
// exported through the allowlisted config JSON, and applyConfigAccountsEntries
// preserves them untouched when the editable list is saved.
func snapshotAccounts() []configAccountSnapshot {
	entries := usage.AccountConfigEntries()
	accounts := make([]configAccountSnapshot, 0, len(entries))
	for _, entry := range entries {
		if entry.Key != "" || entry.Env != "" {
			continue
		}
		accounts = append(accounts, configAccountSnapshot{
			Provider: entry.Provider,
			Name:     entry.Name,
			Home:     entry.Home,
		})
	}
	return accounts
}

func buildConfigSnapshot(configFile string) (configSnapshot, error) {
	agentUpdateSchedule, err := buildAgentUpdateScheduleSnapshot()
	if err != nil {
		return configSnapshot{}, err
	}
	refresh, err := buildSessionRefreshSnapshot()
	if err != nil {
		return configSnapshot{}, err
	}
	agentOrder, tools := snapshotToolOrder(viper.GetStringSlice("agent_order"), update.ConfiguredTools())

	return configSnapshot{
		ConfigFile:             configFile,
		MenubarTitleMode:       normalizedMenubarTitleMode(viper.GetString("menubar_title_mode")),
		MenubarRefreshInterval: normalizedMenubarRefreshInterval(viper.GetString("menubar_refresh_interval")),
		SessionRefreshEnabled:  refresh.Enabled,
		SessionRefreshInterval: refresh.Interval,
		SessionRefreshHour:     refresh.Hour,
		SessionRefreshProblem:  refresh.Problem,
		AgentUpdateProblem:     agentUpdateSchedule.Problem,
		TelemetryEnabled:       viper.GetBool("telemetry_enabled"),
		AgentUpdateSchedule:    agentUpdateSchedule,
		AgentOrder:             agentOrder,
		Tools:                  tools,
		Alert:                  buildConfigAlertSnapshot(),
		Accounts:               snapshotAccounts(),
	}, nil
}

// configScheduleScheduler is the scheduler source for the config API's
// agent-update schedule surface; a var so tests can stub the platform
// scheduler.
var configScheduleScheduler = schedule.GetScheduler

// buildAgentUpdateScheduleSnapshot reads back the persisted agent-update
// schedule straight from the platform scheduler (launchd plist / crontab /
// schtasks). If inspection fails, no settings snapshot can safely be saved:
// reporting "off" would turn an unrelated settings save into a disable.
func buildAgentUpdateScheduleSnapshot() (configScheduleSnapshot, error) {
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("scheduler unavailable: %w", err)
	}
	state, err := scheduler.Describe(schedule.AgentUpdateTask)
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("failed to read the current agent-update schedule: %w", err)
	}
	hour := state.Hour
	if !state.Enabled {
		// Report the effective default the next enable would use, so the
		// settings UI's hour control starts somewhere sensible instead of at
		// midnight just because the schedule is off.
		hour = schedule.DefaultHour
	}
	return configScheduleSnapshot{
		Enabled:  state.Enabled,
		Interval: state.Interval,
		Hour:     hour,
		Problem:  scheduleProblemText(schedule.AgentUpdateTask, state),
	}, nil
}

// buildSessionRefreshSnapshot reports the job that is actually registered, so
// the settings toggle agrees with "oct schedule" and an unrelated save cannot
// turn a job on or off. The saved timing fills in what the platform cannot
// report.
func buildSessionRefreshSnapshot() (configScheduleSnapshot, error) {
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("scheduler unavailable: %w", err)
	}
	state, err := scheduler.Describe(schedule.SessionRefreshTask)
	if err != nil {
		return configScheduleSnapshot{}, fmt.Errorf("failed to read the current session-refresh schedule: %w", err)
	}
	snapshot := configScheduleSnapshot{
		Enabled:  state.Enabled,
		Interval: normalizedConfigRefreshInterval(viper.GetString("session_refresh_interval")),
		Hour:     normalizedConfigRefreshHour(viper.GetInt("session_refresh_hour")),
		Problem:  scheduleProblemText(schedule.SessionRefreshTask, state),
	}
	if state.Enabled && state.Interval != "" {
		snapshot.Interval = state.Interval
		if schedule.IntervalUsesHour(state.Interval) {
			snapshot.Hour = state.Hour
		}
	}
	return snapshot, nil
}

// planSessionRefreshUpdate returns the job change a settings save needs, which
// may be none. It runs before the payload reaches viper, because it compares
// with the saved timing; the caller applies the change after the save.
func planSessionRefreshUpdate(payload configUpdatePayload) (apply func() error, err error) {
	none := func() error { return nil }
	if payload.SessionRefreshEnabled == nil && payload.SessionRefreshInterval == "" && payload.SessionRefreshHour == nil {
		return none, nil
	}
	current, err := buildSessionRefreshSnapshot()
	if err != nil {
		return nil, err
	}
	desired := current
	if payload.SessionRefreshEnabled != nil {
		desired.Enabled = *payload.SessionRefreshEnabled
	}
	if interval, ok, err := normalizeConfigUpdateInterval(payload.SessionRefreshInterval); err != nil {
		return nil, err
	} else if ok {
		desired.Interval = interval
	}
	if hour, ok, err := normalizeConfigUpdateHour(payload.SessionRefreshHour); err != nil {
		return nil, err
	} else if ok {
		desired.Hour = hour
	}
	if desired == current || (!desired.Enabled && !current.Enabled) ||
		(desired.Enabled && current.Enabled && desired.Interval == current.Interval && !schedule.IntervalUsesHour(desired.Interval)) {
		return none, nil
	}
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return nil, fmt.Errorf("scheduler unavailable: %w", err)
	}
	return func() error {
		return setSessionRefreshJob(scheduler, desired.Enabled, desired.Interval, desired.Hour)
	}, nil
}

// applyConfigUpdateAndSave restores the agent-update schedule and the config
// file when a later step fails. The scheduler is a separate store, so a failed
// save must not leave an apparently rejected automatic update enabled.
func applyConfigUpdateAndSave(payload configUpdatePayload) error {
	restoreAgentUpdate := func() error { return nil }
	if desired := payload.AgentUpdateSchedule; desired != nil {
		scheduler, err := configScheduleScheduler()
		if err != nil {
			return fmt.Errorf("scheduler unavailable: %w", err)
		}
		previous, err := scheduler.Describe(schedule.AgentUpdateTask)
		if err != nil {
			return fmt.Errorf("failed to read the current agent-update schedule: %w", err)
		}
		if previous.Enabled && previous.Interval == "" &&
			(desired.Enabled == nil || !*desired.Enabled || strings.TrimSpace(desired.Interval) != "") {
			return fmt.Errorf("cannot change an agent-update schedule with an unknown interval through config update")
		}
		restoreAgentUpdate = func() error { return restoreAgentUpdateSchedule(scheduler, previous) }
	}
	applySessionRefresh, err := planSessionRefreshUpdate(payload)
	if err != nil {
		return err
	}
	if err := applyConfigUpdate(payload); err != nil {
		return err
	}
	undoConfig, err := writeConfigWithUndo()
	if err != nil {
		return errors.Join(fmt.Errorf("failed to write config: %w", err), restoreAgentUpdate())
	}
	if err := applySessionRefresh(); err != nil {
		return errors.Join(err, undoConfig(), restoreAgentUpdate())
	}
	return nil
}

func restoreAgentUpdateSchedule(scheduler schedule.Scheduler, previous schedule.CurrentSchedule) error {
	after, err := scheduler.Describe(schedule.AgentUpdateTask)
	if err == nil && after == previous {
		return nil
	}
	if previous.Enabled {
		err = scheduler.Enable(schedule.AgentUpdateTask, previous.Interval, previous.Hour)
	} else {
		err = scheduler.Disable(schedule.AgentUpdateTask)
	}
	if err != nil {
		return fmt.Errorf("failed to restore previous agent-update schedule: %w", err)
	}
	return nil
}

func applyConfigUpdate(payload configUpdatePayload) error {
	normalizedTools, shouldSetTools, err := normalizeConfigUpdateTools(payload.EnabledTools)
	if err != nil {
		return err
	}
	titleMode, shouldSetTitleMode, err := normalizeConfigUpdateMenubarTitleMode(payload.MenubarTitleMode)
	if err != nil {
		return err
	}
	var refresh string
	if payload.MenubarRefreshInterval != nil {
		refresh = strings.TrimSpace(*payload.MenubarRefreshInterval)
		if duration, err := time.ParseDuration(refresh); err != nil || duration <= 0 {
			return fmt.Errorf("menubar_refresh_interval must be a positive duration")
		}
	}
	interval, shouldSetInterval, err := normalizeConfigUpdateInterval(payload.SessionRefreshInterval)
	if err != nil {
		return err
	}
	hour, shouldSetHour, err := normalizeConfigUpdateHour(payload.SessionRefreshHour)
	if err != nil {
		return err
	}
	agentOrder, shouldSetOrder, err := normalizeConfigUpdateOrder(payload.AgentOrder)
	if err != nil {
		return err
	}
	alert, err := normalizeConfigAlertUpdate(payload.Alert)
	if err != nil {
		return err
	}
	var accounts []usage.AccountEntry
	if payload.Accounts != nil {
		accounts, err = normalizeConfigAccountsUpdate(*payload.Accounts)
		if err != nil {
			return err
		}
	}

	if shouldSetTools {
		setEnabledTools(normalizedTools)
	}
	if shouldSetOrder {
		viper.Set("agent_order", agentOrder)
	}
	if refresh != "" {
		viper.Set("menubar_refresh_interval", refresh)
	}
	if shouldSetTitleMode {
		viper.Set("menubar_title_mode", titleMode)
	}
	if payload.SessionRefreshEnabled != nil {
		viper.Set("session_refresh_enabled", *payload.SessionRefreshEnabled)
	}
	if payload.TelemetryEnabled != nil {
		viper.Set("telemetry_enabled", *payload.TelemetryEnabled)
	}
	if shouldSetInterval {
		viper.Set("session_refresh_interval", interval)
	}
	if shouldSetHour {
		viper.Set("session_refresh_hour", hour)
	}
	applyConfigAlertUpdate(alert)
	if payload.Accounts != nil {
		applyConfigAccountsEntries(accounts)
	}
	return applyAgentUpdateScheduleUpdate(payload.AgentUpdateSchedule)
}

// applyAgentUpdateScheduleUpdate syncs the platform scheduler with the
// payload's desired agent-update schedule. The settings UI sends the full
// payload on every save, so an update matching the persisted scheduler state
// is skipped — only a real change runs Enable/Disable (rewriting the launchd
// plist or crontab). An enabled payload with no usable interval is the
// round-trip of an "enabled, interval unknown" state: it passes only when the
// current state matches, never guesses an interval.
func applyAgentUpdateScheduleUpdate(payload *configScheduleUpdatePayload) error {
	if payload == nil {
		return nil
	}
	enabled := payload.Enabled != nil && *payload.Enabled
	scheduler, err := configScheduleScheduler()
	if err != nil {
		return fmt.Errorf("scheduler unavailable: %w", err)
	}
	current, err := scheduler.Describe(schedule.AgentUpdateTask)
	if err != nil {
		return fmt.Errorf("failed to read the current agent-update schedule: %w", err)
	}

	hour := schedule.DefaultHour
	if payload.Hour != nil {
		if *payload.Hour < 0 || *payload.Hour > 23 {
			return fmt.Errorf("invalid agent_update_schedule hour %d (must be 0-23)", *payload.Hour)
		}
		hour = *payload.Hour
	}
	if !enabled {
		if !current.Enabled {
			return nil
		}
		if err := scheduler.Disable(schedule.AgentUpdateTask); err != nil {
			return fmt.Errorf("failed to disable the agent-update schedule: %w", err)
		}
		return nil
	}

	interval := strings.TrimSpace(payload.Interval)
	parsed, err := schedule.ParseInterval(interval)
	if err != nil {
		if interval == "" && current.Enabled {
			return nil
		}
		return fmt.Errorf("invalid agent_update_schedule interval: %w", err)
	}
	if current.Enabled && current.Interval == parsed &&
		(!schedule.IntervalUsesHour(parsed) || current.Hour == hour) {
		return nil
	}
	if err := scheduler.Enable(schedule.AgentUpdateTask, parsed, hour); err != nil {
		return fmt.Errorf("failed to enable the agent-update schedule: %w", err)
	}
	return nil
}

func configToolEnabled(enabledTools []string, tool update.Tool) bool {
	if update.AllToolsEnabled(enabledTools) {
		return true
	}
	// Comma-joined entries are legal config values (GetStringSlice keeps
	// them intact) and every other consumer splits them, so a snapshot
	// flag must not disagree with what usage actually fetches.
	for _, part := range splitConfigEntries(enabledTools) {
		if tool.MatchesName(part) {
			return true
		}
	}
	return false
}

func normalizeConfigUpdateTools(rawTools []string) ([]string, bool, error) {
	if rawTools == nil {
		return nil, false, nil
	}
	normalized := make([]string, 0, len(rawTools))
	seen := map[string]bool{}
	for _, rawTool := range rawTools {
		name, ok := canonicalConfigProvider(rawTool)
		if !ok {
			return nil, false, fmt.Errorf("unknown provider: %s", rawTool)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		normalized = append(normalized, name)
	}
	return normalized, true, nil
}

// normalizeConfigUpdateOrder validates and canonicalizes the order sent by a
// settings save. It deliberately does not pad the list with catalog
// defaults: the snapshot mirrors the config file, so the save must write
// back exactly what the UI showed the user.
func normalizeConfigUpdateOrder(rawOrder []string) ([]string, bool, error) {
	if rawOrder == nil {
		return nil, false, nil
	}
	if len(rawOrder) == 0 {
		return nil, false, fmt.Errorf("agent_order must include at least one provider")
	}

	normalized := make([]string, 0, len(rawOrder))
	seen := map[string]bool{}
	for _, rawTool := range rawOrder {
		name, ok := canonicalConfigProvider(rawTool)
		if !ok {
			return nil, false, fmt.Errorf("unknown provider in agent_order: %s", rawTool)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		normalized = append(normalized, name)
	}
	return normalized, true, nil
}

func normalizeConfigUpdateMenubarTitleMode(rawMode string) (string, bool, error) {
	rawMode = strings.TrimSpace(strings.ToLower(rawMode))
	if rawMode == "" {
		return "", false, nil
	}
	if rawMode != "oct" && rawMode != "compact" {
		return "", false, fmt.Errorf("invalid menubar_title_mode %q (use oct or compact)", rawMode)
	}
	return rawMode, true, nil
}

func normalizeConfigUpdateInterval(rawInterval string) (string, bool, error) {
	rawInterval = strings.TrimSpace(rawInterval)
	if rawInterval == "" {
		return "", false, nil
	}
	interval, err := schedule.ParseInterval(rawInterval)
	if err != nil {
		return "", false, err
	}
	return interval, true, nil
}

func normalizeConfigUpdateHour(rawHour *int) (int, bool, error) {
	if rawHour == nil {
		return 0, false, nil
	}
	if *rawHour < 0 || *rawHour > 23 {
		return 0, false, fmt.Errorf("invalid session_refresh_hour %d (must be 0-23)", *rawHour)
	}
	return *rawHour, true, nil
}

func normalizedMenubarTitleMode(rawMode string) string {
	rawMode = strings.TrimSpace(strings.ToLower(rawMode))
	if rawMode != "oct" && rawMode != "compact" {
		return "oct"
	}
	return rawMode
}

// normalizedMenubarRefreshInterval mirrors the Go menubar's own parser
// (menubarRefreshInterval): Go-duration strings, defaulting to "1m" when
// empty or invalid, so the Swift app receives exactly what the legacy
// menubar would act on.
func normalizedMenubarRefreshInterval(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "1m"
	}
	if duration, err := time.ParseDuration(raw); err != nil || duration <= 0 {
		return "1m"
	}
	return raw
}

func normalizedConfigRefreshInterval(rawInterval string) string {
	interval, err := schedule.ParseInterval(rawInterval)
	if err != nil {
		return "daily"
	}
	return interval
}

func normalizedConfigRefreshHour(rawHour int) int {
	if rawHour < 0 || rawHour > 23 {
		return 9
	}
	return rawHour
}

func canonicalConfigTool(rawTool string) (update.Tool, bool) {
	for _, tool := range update.Tools {
		if tool.MatchesName(rawTool) {
			return tool, true
		}
	}
	return update.Tool{}, false
}

// canonicalConfigProvider resolves a raw config entry to its canonical config
// value, accepting both installable tools and standalone usage providers.
func canonicalConfigProvider(rawTool string) (string, bool) {
	if tool, ok := canonicalConfigTool(rawTool); ok {
		return tool.BinaryName, true
	}
	if p, ok := usage.LookupStandalone(rawTool); ok {
		return p.Name, true
	}
	return "", false
}

// standaloneProviderEnabled follows usage's opt-in authority: when
// every tool is enabled, agent_order opts standalone providers in too.
func standaloneProviderEnabled(enabledTools, agentOrder []string, p usage.Provider) bool {
	if update.AllToolsEnabled(enabledTools) {
		enabledTools = append(append([]string{}, enabledTools...), agentOrder...)
	}
	for _, part := range splitConfigEntries(enabledTools) {
		if resolved, ok := usage.LookupStandalone(part); ok && resolved.Name == p.Name {
			return true
		}
	}
	return false
}

func configPathForDisplay() string {
	if used := viper.ConfigFileUsed(); used != "" {
		return used
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "$HOME/.oct/config.yaml"
	}
	return filepath.Join(home, ".oct", "config.yaml")
}
