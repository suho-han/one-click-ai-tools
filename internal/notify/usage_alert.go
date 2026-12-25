package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

type UsageAlertConfig struct {
	Enabled         bool
	ThresholdPct    float64 // legacy global threshold fallback
	CooldownMinutes int
	StatePath       string

	QuietUntil        time.Time                     // zero value = quiet timer off
	GlobalThresholds  map[string]float64            // window -> threshold
	ProviderThreshold map[string]map[string]float64 // provider -> window -> threshold
}

type alertState struct {
	LastSent      map[string]time.Time `json:"last_sent"`
	LastThreshold map[string]float64   `json:"last_threshold,omitempty"`
	SnoozedUntil  map[string]time.Time `json:"snoozed_until,omitempty"`
	// LastReset is the window reset time reported when the alert was sent.
	LastReset map[string]time.Time `json:"last_reset,omitempty"`
}

type alertHit struct {
	Window    string
	Value     float64
	Threshold float64
}

type alertPriority string

const (
	alertPriorityNormal alertPriority = "normal"
	alertPriorityHigh   alertPriority = "high"
)

// Defaults shared with the CLI commands that render and edit alert config;
// defining them here keeps the interactive TUI, the config API snapshots,
// viper's defaults, and runtime evaluation agreeing.
const (
	// DefaultUsageAlertThresholdPercent is the fallback threshold when no
	// window threshold and no default threshold are configured.
	DefaultUsageAlertThresholdPercent = 80.0
	// DefaultUsageAlertCooldownMinutes spaces repeat notifications apart.
	DefaultUsageAlertCooldownMinutes = 360
	// cooldownClearMarginPercent is how far below its threshold a window must
	// fall before the next crossing alerts again, so a value hovering at the
	// threshold does not alert on every upward crossing.
	cooldownClearMarginPercent = 5.0
)

var notifyFn = sendOSNotification

// SetNotifier replaces OS delivery so tests outside this package never send a
// real notification. The returned func restores the previous notifier.
func SetNotifier(fn func(title, message string) error) (restore func()) {
	previous := notifyFn
	notifyFn = fn
	return func() { notifyFn = previous }
}

func MaybeSendUsageAlerts(results []usage.UsageResult, cfg UsageAlertConfig, now time.Time) error {
	if !cfg.Enabled {
		return nil
	}
	cfg = normalizeConfig(cfg)

	// Serialize the read-modify-write below across processes: monitor, the
	// menubar's usage --notify, and the scheduled task can run concurrently
	// and would otherwise clobber each other's LastSent bookkeeping.
	unlock, lockErr := lockStateFile(cfg.StatePath)
	if lockErr != nil {
		// Proceed unlocked but say so: a held/unwritable lock means the
		// read-modify-write below can clobber a concurrent run's LastSent.
		log.Printf("usage alert: state lock unavailable (%v); continuing unlocked", lockErr)
	} else {
		defer unlock()
	}
	st, err := loadState(cfg.StatePath)
	if err != nil {
		return err
	}
	var failures []error
	stateChanged := cleanupExpiredSnooze(&st, now)

	cooldown := time.Duration(cfg.CooldownMinutes) * time.Minute
	var sentAny bool
	for _, r := range results {
		if clearDroppedCooldowns(&st, r, cfg) {
			stateChanged = true
		}
		hits := overThresholdKeys(r, cfg)
		for _, h := range hits {
			key := cooldownKey(r.Provider, h.Window)
			// A new window starts once the recorded reset has passed and the
			// provider reports a later one (stale data keeps naming the old).
			nextReset, hasNext := parseResetTime(r.BucketResets[h.Window])
			hasNext = hasNext && nextReset.After(now)
			if reset, ok := st.LastReset[key]; ok && hasNext && !now.Before(reset) {
				clearCooldown(&st, key)
				stateChanged = true
			}
			if isSnoozed(st, r.Provider, h.Window, now) {
				continue
			}
			lastSent, hasSent := st.LastSent[key]
			lastThreshold := st.LastThreshold[key]
			// Exhaustion is one more level above any configured threshold, so
			// reaching 100% alerts once even within the cooldown.
			level := h.Threshold
			if h.Value >= 100 {
				level = 100
			}

			if hasSent && now.Sub(lastSent) < cooldown {
				// Allow immediate notification if a higher level was reached.
				if level <= lastThreshold {
					continue
				}
			}

			if cfg.QuietUntil.After(now) {
				continue
			}

			priority := computeAlertPriority(h.Value)
			msg := fmt.Sprintf("[%s] %s %s usage %.1f%% (threshold %.1f%%)", strings.ToUpper(string(priority)), r.Provider, h.Window, h.Value, h.Threshold)
			if err := notifyFn("oct usage alert", msg); err == nil {
				st.LastSent[key] = now
				st.LastThreshold[key] = level
				// A result without a reset time says nothing about the recorded
				// one, which still tells when the next window starts.
				if hasNext {
					st.LastReset[key] = nextReset
				}
				sentAny = true
			} else {
				failures = append(failures, fmt.Errorf("notify %s: %w", key, err))
			}
		}
	}
	if sentAny || stateChanged {
		if err := saveState(cfg.StatePath, st); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func normalizeConfig(cfg UsageAlertConfig) UsageAlertConfig {
	if cfg.ThresholdPct <= 0 {
		cfg.ThresholdPct = DefaultUsageAlertThresholdPercent
	}
	if cfg.CooldownMinutes <= 0 {
		cfg.CooldownMinutes = DefaultUsageAlertCooldownMinutes
	}
	if cfg.StatePath == "" {
		home, _ := os.UserHomeDir()
		cfg.StatePath = filepath.Join(home, ".oct", "state", "usage-alert-state.json")
	}
	if cfg.GlobalThresholds == nil {
		cfg.GlobalThresholds = map[string]float64{}
	}
	if _, ok := cfg.GlobalThresholds["default"]; !ok {
		cfg.GlobalThresholds["default"] = cfg.ThresholdPct
	}
	if cfg.ProviderThreshold == nil {
		cfg.ProviderThreshold = map[string]map[string]float64{}
	}
	return cfg
}

func overThresholdKeys(r usage.UsageResult, cfg UsageAlertConfig) []alertHit {
	var hits []alertHit
	collect := func(window string, v float64) {
		thr := thresholdFor(cfg, r.Provider, window)
		if v >= thr {
			hits = append(hits, alertHit{Window: window, Value: v, Threshold: thr})
		}
	}

	unit := strings.ToLower(strings.TrimSpace(r.Unit))
	if unit != "percent" {
		// Count-based results (Copilot's AIC) carry their percentage only in
		// the quota bucket; Used and the other buckets are raw amounts.
		if v, ok := parsePercent(r.Buckets["quota"]); ok {
			collect("quota", v)
		}
		return hits
	}

	// Most fetchers mirror a bucket (usually "5h") into Used for display.
	// Alerting both keys would send two OS notifications per cycle for the
	// same number, so "current" only alerts when it carries its own value.
	current, hasCurrent := parsePercent(r.Used)
	for _, raw := range r.Buckets {
		if bucket, ok := parsePercent(raw); ok && hasCurrent && bucket == current {
			hasCurrent = false
			break
		}
	}
	if hasCurrent {
		collect("current", current)
	}
	keys := make([]string, 0, len(r.Buckets))
	for k := range r.Buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := parsePercent(r.Buckets[k]); ok {
			collect(k, v)
		}
	}
	return hits
}

// clearDroppedCooldowns forgets the cooldown of every window measured at least
// cooldownClearMarginPercent below its threshold, so the next crossing alerts again. A missing or unreadable
// value is not a drop.
func clearDroppedCooldowns(st *alertState, r usage.UsageResult, cfg UsageAlertConfig) bool {
	changed := false
	check := func(window, raw string) {
		v, ok := parsePercent(raw)
		key := cooldownKey(r.Provider, window)
		if _, sent := st.LastSent[key]; sent && ok && v <= thresholdFor(cfg, r.Provider, window)-cooldownClearMarginPercent {
			clearCooldown(st, key)
			changed = true
		}
	}

	if strings.ToLower(strings.TrimSpace(r.Unit)) != "percent" {
		check("quota", r.Buckets["quota"])
		return changed
	}
	// Failed and unconfigured rows may carry a placeholder "0" in Used.
	if r.Status == "" || r.Status == "ok" {
		check("current", r.Used)
	}
	for window, raw := range r.Buckets {
		check(window, raw)
	}
	return changed
}

func cooldownKey(provider, window string) string {
	return strings.ToLower(provider) + ":" + window
}

func clearCooldown(st *alertState, key string) {
	delete(st.LastSent, key)
	delete(st.LastThreshold, key)
	delete(st.LastReset, key)
}

// parseResetTime reads a UsageResult.BucketResets value: RFC3339 or epoch
// seconds/milliseconds.
func parseResetTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, true
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
		if n > 10_000_000_000 {
			return time.UnixMilli(n), true
		}
		return time.Unix(n, 0), true
	}
	return time.Time{}, false
}

func thresholdFor(cfg UsageAlertConfig, provider, window string) float64 {
	p := strings.ToLower(strings.TrimSpace(provider))
	// Thresholds may be stored under any provider alias; canonicalize so the
	// lookup matches UsageResult.Provider.
	if canonical, ok := usage.CanonicalProviderName(p); ok {
		p = canonical
	}
	w := strings.ToLower(strings.TrimSpace(window))

	if pm, ok := cfg.ProviderThreshold[p]; ok {
		if v, ok := pm[w]; ok && v > 0 {
			return v
		}
		if v, ok := pm["default"]; ok && v > 0 {
			return v
		}
	}
	if v, ok := cfg.GlobalThresholds[w]; ok && v > 0 {
		return v
	}
	if v, ok := cfg.GlobalThresholds["default"]; ok && v > 0 {
		return v
	}
	return cfg.ThresholdPct
}

func snoozeKey(provider, window string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	// Results say "claude-code" where the CLI stores "claude"; one canonical
	// form makes both meet.
	if canonical, ok := usage.CanonicalProviderName(provider); ok {
		provider = canonical
	}
	window = strings.ToLower(strings.TrimSpace(window))
	if provider == "" && window == "" {
		return "global"
	}
	if provider != "" && window == "" {
		return "provider:" + provider
	}
	if provider == "" {
		return "window:" + window
	}
	return "provider:" + provider + ":window:" + window
}

// canonicalSnoozeKey rewrites a stored key, which may name the provider in any
// of its forms, into the form snoozeKey produces.
func canonicalSnoozeKey(key string) string {
	rest, ok := strings.CutPrefix(key, "provider:")
	if !ok {
		return key
	}
	provider, window, _ := strings.Cut(rest, ":window:")
	return snoozeKey(provider, window)
}

func isSnoozed(st alertState, provider, window string, now time.Time) bool {
	wanted := map[string]bool{
		snoozeKey(provider, window): true,
		snoozeKey(provider, ""):     true,
		snoozeKey("", window):       true,
		snoozeKey("", ""):           true,
	}
	for k, until := range st.SnoozedUntil {
		if now.Before(until) && wanted[canonicalSnoozeKey(k)] {
			return true
		}
	}
	return false
}

// deleteSnooze removes every stored form of a snooze key.
func deleteSnooze(st *alertState, key string) {
	for k := range st.SnoozedUntil {
		if canonicalSnoozeKey(k) == key {
			delete(st.SnoozedUntil, k)
		}
	}
}

func cleanupExpiredSnooze(st *alertState, now time.Time) bool {
	if st == nil || st.SnoozedUntil == nil {
		return false
	}
	changed := false
	for k, until := range st.SnoozedUntil {
		if !now.Before(until) {
			delete(st.SnoozedUntil, k)
			changed = true
		}
	}
	return changed
}

func SetSnooze(path, provider, window string, until time.Time) error {
	// Serialize with MaybeSendUsageAlerts so a concurrent alert check cannot
	// overwrite the snooze it just read past.
	if unlock, err := lockStateFile(path); err == nil {
		defer unlock()
	}
	st, err := loadState(path)
	if err != nil {
		return err
	}
	key := snoozeKey(provider, window)
	deleteSnooze(&st, key)
	st.SnoozedUntil[key] = until
	return saveState(path, st)
}

func ClearSnooze(path, provider, window string) error {
	if unlock, err := lockStateFile(path); err == nil {
		defer unlock()
	}
	st, err := loadState(path)
	if err != nil {
		return err
	}
	deleteSnooze(&st, snoozeKey(provider, window))
	return saveState(path, st)
}

func GetSnooze(path string) (map[string]time.Time, error) {
	st, err := loadState(path)
	return st.SnoozedUntil, err
}

func parsePercent(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "%")), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// computeAlertPriority grades a hit. Hits only exist at or over their
// threshold (overThresholdKeys filters below-threshold windows), so the
// meaningful escalation is exhaustion: crossing the threshold is a normal
// heads-up, a window at 100% is high.
func computeAlertPriority(value float64) alertPriority {
	if value >= 100 {
		return alertPriorityHigh
	}
	return alertPriorityNormal
}

func loadState(path string) (alertState, error) {
	b, err := os.ReadFile(path)
	var st alertState
	if err == nil {
		if err := json.Unmarshal(b, &st); err != nil {
			return alertState{}, fmt.Errorf("decode alert state %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return alertState{}, err
	}
	if st.LastSent == nil {
		st.LastSent = map[string]time.Time{}
	}
	if st.LastThreshold == nil {
		st.LastThreshold = map[string]float64{}
	}
	if st.SnoozedUntil == nil {
		st.SnoozedUntil = map[string]time.Time{}
	}
	if st.LastReset == nil {
		st.LastReset = map[string]time.Time{}
	}
	return st, nil
}

func saveState(path string, st alertState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	// 0600: the state exposes per-provider usage patterns to other local users.
	return fsutil.WriteFileAtomic(path, b, 0600)
}

// notifyCommandTimeout bounds the OS notification subprocess (osascript can
// otherwise block indefinitely on a permission dialog).
var notifyCommandTimeout = 15 * time.Second

func appleScriptStringLiteral(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func windowsNotificationCmd(ctx context.Context, title, message string) *exec.Cmd {
	// Pass the payload through the environment: PowerShell never parses it as
	// code, so quotes, $(), backticks and newlines cannot escape the string.
	script := "[System.Reflection.Assembly]::LoadWithPartialName('System.Windows.Forms') | Out-Null; [System.Windows.Forms.MessageBox]::Show($env:OCT_NOTIFY_MESSAGE,$env:OCT_NOTIFY_TITLE)"
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", script)
	cmd.Env = append(os.Environ(),
		"OCT_NOTIFY_TITLE="+title,
		"OCT_NOTIFY_MESSAGE="+message,
	)
	return cmd
}

func sendOSNotification(title, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyCommandTimeout)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf("display notification %s with title %s", appleScriptStringLiteral(message), appleScriptStringLiteral(title))
		return exec.CommandContext(ctx, "osascript", "-e", script).Run()
	case "linux":
		return exec.CommandContext(ctx, "notify-send", title, message).Run()
	case "windows":
		cmd := windowsNotificationCmd(ctx, title, message)
		return cmd.Run()
	default:
		return fmt.Errorf("unsupported OS for notification")
	}
}
