package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/manifoldco/promptui"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/notify"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

var alertCmd = &cobra.Command{
	Use:     "alert",
	GroupID: "manage",
	Short:   "🚨 Interactive usage alert setup and testing",
	Long: `With no subcommand, open interactive alert setup for common global settings.
Use oct config for provider, display, and general configuration.
Use the subcommands below for advanced provider thresholds, alert tests, and snooze management.`,
	Example: `  oct alert
  oct alert config show
  oct alert config set enabled true
  oct alert config set threshold_percent 85
  oct alert config set quiet 2h
  oct alert config set-provider-threshold 5h 90 --provider codex
  oct alert snooze set --duration 2h
  oct alert test --provider codex --window 5h --value 91`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !isTerminalPrompt(cmd.InOrStdin(), cmd.OutOrStdout()) {
			return errors.New("interactive alert setup needs a terminal; use oct alert config set <key> <value>")
		}
		return runInteractiveAlert(cmd.InOrStdin(), cmd.OutOrStdout())
	},
}

var alertConfigCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage usage alert config",
}

var alertConfigShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show effective usage alert config",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := buildAlertConfigFromViper(viper.GetBool("usage_alert_enabled"))
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(alertConfigReportFrom(cfg))
		}
		printAlertConfig(cmd.OutOrStdout(), cfg)
		return nil
	},
}

type alertConfigReport struct {
	Enabled            bool                          `json:"enabled"`
	ThresholdPercent   float64                       `json:"threshold_percent"`
	CooldownMinutes    int                           `json:"cooldown_minutes"`
	QuietUntil         string                        `json:"quiet_until,omitempty"`
	StatePath          string                        `json:"state_path"`
	Thresholds         map[string]float64            `json:"thresholds"`
	ProviderThresholds map[string]map[string]float64 `json:"provider_thresholds"`
}

func alertConfigReportFrom(cfg notify.UsageAlertConfig) alertConfigReport {
	report := alertConfigReport{
		Enabled:            cfg.Enabled,
		ThresholdPercent:   cfg.ThresholdPct,
		CooldownMinutes:    cfg.CooldownMinutes,
		StatePath:          getAlertStatePath(),
		Thresholds:         cfg.GlobalThresholds,
		ProviderThresholds: cfg.ProviderThreshold,
	}
	if cfg.QuietUntil.After(time.Now()) {
		report.QuietUntil = cfg.QuietUntil.Format(time.RFC3339)
	}
	return report
}

func printAlertConfig(w io.Writer, cfg notify.UsageAlertConfig) {
	fmt.Fprintf(w, "enabled: %t\n", cfg.Enabled)
	fmt.Fprintf(w, "threshold_percent: %s\n", formatAlertSettingNumber(cfg.ThresholdPct))
	fmt.Fprintf(w, "cooldown_minutes: %d\n", cfg.CooldownMinutes)
	fmt.Fprintf(w, "quiet: %s\n", alertQuietDisplay(cfg, time.Now()))
	for _, window := range slices.Sorted(maps.Keys(cfg.GlobalThresholds)) {
		fmt.Fprintf(w, "threshold.%s: %s\n", window, formatAlertSettingNumber(cfg.GlobalThresholds[window]))
	}
	for _, provider := range slices.Sorted(maps.Keys(cfg.ProviderThreshold)) {
		windows := cfg.ProviderThreshold[provider]
		for _, window := range slices.Sorted(maps.Keys(windows)) {
			fmt.Fprintf(w, "provider.%s.%s: %s\n", provider, window, formatAlertSettingNumber(windows[window]))
		}
	}
	fmt.Fprintf(w, "state file: %s\n", getAlertStatePath())
}

var alertConfigSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set usage alert config value",
	Long: `Set one usage alert value. Keys:
  enabled                       true or false
  threshold_percent             default alert threshold (above 0, up to 99)
  cooldown_minutes              minutes between repeat alerts
  quiet                         off, 1h, 2h, 4h, 6h or 12h
  threshold.<window>            threshold for one window (5h, 7d, 1m, default)
  provider.<name>.<window>      threshold for one provider and window`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := strings.TrimSpace(args[0])
		val := strings.TrimSpace(args[1])
		if err := setAlertConfigValue(key, val); err != nil {
			return fmt.Errorf("invalid alert config: %w", err)
		}
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "alert config updated.")
		return nil
	},
}

var alertConfigSetProviderThresholdCmd = &cobra.Command{
	Use:   "set-provider-threshold <window> <value>",
	Short: "Set provider threshold with interactive provider selection",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		window := strings.TrimSpace(args[0])
		value := strings.TrimSpace(args[1])
		provider, _ := cmd.Flags().GetString("provider")
		provider = strings.TrimSpace(strings.ToLower(provider))
		if provider == "" {
			picked, err := pickProviderInteractive(providerOptions())
			if err != nil {
				return fmt.Errorf("provider selection failed: %w", err)
			}
			provider = picked
		}
		if provider == "" {
			return errors.New("provider is required")
		}
		if err := setAlertConfigValue(fmt.Sprintf("provider.%s.%s", provider, strings.ToLower(window)), value); err != nil {
			return fmt.Errorf("invalid alert config: %w", err)
		}
		if err := writeConfig(); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "alert provider threshold updated: provider=%s window=%s value=%s\n", provider, strings.ToLower(window), value)
		return nil
	},
}

var alertTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Test usage alert decision with synthetic input",
	RunE: func(cmd *cobra.Command, args []string) error {
		provider, _ := cmd.Flags().GetString("provider")
		window, _ := cmd.Flags().GetString("window")
		value, _ := cmd.Flags().GetFloat64("value")
		quietNow, _ := cmd.Flags().GetBool("quiet-now")

		if provider == "" {
			provider = "codex"
		}
		if window == "" {
			window = "5h"
		}
		if canonical, ok := usage.CanonicalProviderName(provider); ok {
			provider = canonical
		}

		cfg := buildAlertConfigFromViper(true)
		// A synthetic value must neither start nor clear a real cooldown, and a
		// real one must not swallow the test, so use a throwaway state file.
		stateDir, err := os.MkdirTemp("", "oct-alert-test-")
		if err != nil {
			return fmt.Errorf("alert test failed: %w", err)
		}
		defer os.RemoveAll(stateDir)
		cfg.StatePath = filepath.Join(stateDir, "state.json")

		r := usage.UsageResult{Provider: provider, Unit: "percent", Used: fmt.Sprintf("%.1f", value), Buckets: map[string]string{window: fmt.Sprintf("%.1f", value)}}
		now := time.Now()
		if quietNow {
			cfg.QuietUntil = now.Add(time.Hour)
		}
		if err := notify.MaybeSendUsageAlerts([]usage.UsageResult{r}, cfg, now); err != nil {
			return fmt.Errorf("alert test failed: %w", err)
		}

		threshold := cfg.ThresholdPct
		if t, ok := cfg.GlobalThresholds[window]; ok && t > 0 {
			threshold = t
		}
		if pm, ok := cfg.ProviderThreshold[strings.ToLower(provider)]; ok {
			if t, ok := pm[window]; ok && t > 0 {
				threshold = t
			} else if t, ok := pm["default"]; ok && t > 0 {
				threshold = t
			}
		}

		priority := alertPriorityLabel(value, threshold)
		fmt.Fprintf(cmd.OutOrStdout(), "provider=%s window=%s value=%.1f threshold=%.1f priority=%s quiet=%s\n", provider, window, value, threshold, priority, alertQuietDisplay(cfg, now))
		fmt.Fprintln(cmd.OutOrStdout(), "test executed (notification may be suppressed by the quiet timer; cooldown and snooze are not applied).")
		return nil
	},
}

var alertSnoozeCmd = &cobra.Command{Use: "snooze", Short: "Manage alert snooze"}

var alertSnoozeSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Set snooze duration",
	RunE: func(cmd *cobra.Command, args []string) error {
		duration, _ := cmd.Flags().GetDuration("duration")
		provider, _ := cmd.Flags().GetString("provider")
		window, _ := cmd.Flags().GetString("window")
		if duration <= 0 {
			return errors.New("duration must be > 0, e.g. --duration 2h")
		}
		statePath := getAlertStatePath()
		until := time.Now().Add(duration)
		if canonical, ok := usage.CanonicalProviderName(provider); ok {
			provider = canonical
		}
		if err := notify.SetSnooze(statePath, provider, window, until); err != nil {
			return fmt.Errorf("failed to set snooze: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "snooze set key=%s until=%s\n", snoozeDisplayKey(provider, window), until.Format(time.RFC3339))
		return nil
	},
}

var alertSnoozeShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show active snoozes",
	RunE: func(cmd *cobra.Command, args []string) error {
		statePath := getAlertStatePath()
		m, err := notify.GetSnooze(statePath)
		if err != nil {
			return fmt.Errorf("failed to load snooze: %w", err)
		}
		if len(m) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "no active snooze")
			return nil
		}
		now := time.Now()
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			until := m[k]
			status := "expired"
			if now.Before(until) {
				status = "active"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s -> %s (%s)\n", k, until.Format(time.RFC3339), status)
		}
		return nil
	},
}

var alertSnoozeClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear snooze",
	RunE: func(cmd *cobra.Command, args []string) error {
		provider, _ := cmd.Flags().GetString("provider")
		window, _ := cmd.Flags().GetString("window")
		statePath := getAlertStatePath()
		if canonical, ok := usage.CanonicalProviderName(provider); ok {
			provider = canonical
		}
		if err := notify.ClearSnooze(statePath, provider, window); err != nil {
			return fmt.Errorf("failed to clear snooze: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "snooze cleared key=%s\n", snoozeDisplayKey(provider, window))
		return nil
	},
}

func setAlertConfigValue(key, val string) error {
	key = strings.TrimSpace(strings.ToLower(key))
	val = strings.TrimSpace(val)
	switch key {
	case "enabled":
		enabled, err := parseAlertBool(val)
		if err != nil {
			return err
		}
		viper.Set("usage_alert_enabled", enabled)
		return nil
	case "cooldown_minutes":
		n, err := strconv.Atoi(val)
		if err != nil || n <= 0 {
			return fmt.Errorf("invalid cooldown_minutes %q: must be a positive integer", val)
		}
		viper.Set("usage_alert_cooldown_minutes", n)
		return nil
	case "threshold_percent":
		f, err := parseAlertPercent("threshold_percent", val)
		if err != nil {
			return err
		}
		viper.Set("usage_alert_threshold_percent", f)
		// A stored thresholds.default is evaluated first, so it has to follow.
		viper.Set("usage_alert_thresholds.default", f)
		return nil
	case "quiet":
		until, err := alertQuietUntilFromChoice(val)
		if err != nil {
			return err
		}
		if until.IsZero() {
			viper.Set("usage_alert_quiet_until", "")
			return nil
		}
		viper.Set("usage_alert_quiet_until", until.Format(time.RFC3339))
		return nil
	}

	if strings.HasPrefix(key, "threshold.") {
		window := strings.TrimSpace(strings.TrimPrefix(key, "threshold."))
		if window == "" {
			return fmt.Errorf("invalid key: threshold.<window> expected")
		}
		f, err := parseAlertPercent("threshold", val)
		if err != nil {
			return err
		}
		viper.Set("usage_alert_thresholds."+strings.ToLower(window), f)
		return nil
	}

	if strings.HasPrefix(key, "provider.") {
		rest := strings.TrimPrefix(key, "provider.")
		parts := strings.Split(rest, ".")
		if len(parts) != 2 {
			return fmt.Errorf("invalid key: provider.<name>.<window|default> expected")
		}
		provider := strings.TrimSpace(parts[0])
		window := strings.TrimSpace(parts[1])
		if provider == "" || window == "" {
			return fmt.Errorf("invalid key: provider.<name>.<window|default> expected")
		}
		f, err := parseAlertPercent("provider threshold", val)
		if err != nil {
			return err
		}
		provider = strings.ToLower(provider)
		// Store the canonical registry name so the key matches
		// UsageResult.Provider at evaluation time (e.g. "mmx" -> "minimax").
		if canonical, ok := usage.CanonicalProviderName(provider); ok {
			provider = canonical
		}
		window = strings.ToLower(window)
		viper.Set("usage_alert_provider_thresholds."+provider+"."+window, f)
		return nil
	}

	return fmt.Errorf("supported keys: enabled, cooldown_minutes, threshold_percent, quiet, threshold.<window>, provider.<name>.<window|default>")
}

func parseAlertBool(val string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "t", "yes", "y", "on":
		return true, nil
	case "0", "false", "f", "no", "n", "off":
		return false, nil
	default:
		return false, fmt.Errorf("invalid enabled value %q: use true or false", val)
	}
}

func parseAlertPercent(name, val string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %v", name, val, err)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("invalid %s %q: must be finite", name, val)
	}
	if f <= 0 || f > 99 {
		return 0, fmt.Errorf("invalid %s %.1f: must be > 0 and <= 99", name, f)
	}
	return f, nil
}

// alertQuietChoices are the preset quiet timer durations offered by the CLI,
// the interactive TUI, and the menubar settings picker.
var alertQuietChoices = []time.Duration{time.Hour, 2 * time.Hour, 4 * time.Hour, 6 * time.Hour, 12 * time.Hour}

// alertQuietUntilFromChoice maps a quiet timer choice ("off", "1h", ..., "12h")
// to the absolute time alerts stay quiet until. A zero time means "off".
func alertQuietUntilFromChoice(val string) (time.Time, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "0", "off", "none":
		return time.Time{}, nil
	}
	for _, choice := range alertQuietChoices {
		if strings.EqualFold(strings.TrimSpace(val), alertQuietChoiceLabel(choice)) {
			return time.Now().Add(choice), nil
		}
	}
	labels := make([]string, 0, len(alertQuietChoices)+1)
	labels = append(labels, "off")
	for _, choice := range alertQuietChoices {
		labels = append(labels, alertQuietChoiceLabel(choice))
	}
	return time.Time{}, fmt.Errorf("invalid quiet choice %q: use %s", val, strings.Join(labels, ", "))
}

func alertQuietChoiceLabel(d time.Duration) string {
	return strconv.FormatInt(int64(d.Hours()), 10) + "h"
}

func alertQuietDisplay(cfg notify.UsageAlertConfig, now time.Time) string {
	if !cfg.QuietUntil.After(now) {
		return "off"
	}
	return "active until " + cfg.QuietUntil.Format(time.RFC3339)
}

func providerOptions() []string {
	// Derived from the provider registry so newly added providers show up
	// without editing this command: installable providers are fetched by
	// default, standalone ones only when opted into. Names are canonical
	// registry keys, matching UsageResult.Provider (and therefore the
	// threshold/snooze lookup keys).
	return usage.AlertProviderNames()
}

func pickProviderInteractive(options []string) (string, error) {
	if len(options) == 0 {
		return "", fmt.Errorf("no providers available")
	}

	selector := promptui.Select{
		Label: "Select provider",
		Items: options,
		Size:  len(options),
	}

	idx, value, err := selector.Run()
	if err != nil {
		return "", err
	}
	if idx < 0 || idx >= len(options) {
		return "", fmt.Errorf("invalid selection")
	}
	return value, nil
}

func getAlertStatePath() string {
	p := strings.TrimSpace(viper.GetString("usage_alert_state_path"))
	if p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".oct/state/usage-alert-state.json"
	}
	return filepath.Join(home, ".oct", "state", "usage-alert-state.json")
}

func snoozeDisplayKey(provider, window string) string {
	provider = strings.TrimSpace(provider)
	window = strings.TrimSpace(window)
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

func alertPriorityLabel(value, threshold float64) string {
	if value >= threshold {
		return "HIGH"
	}
	return "NORMAL"
}

func parseThresholdMap(raw map[string]any) map[string]float64 {
	out := map[string]float64{}
	for k, v := range raw {
		switch x := v.(type) {
		case int:
			out[strings.ToLower(k)] = float64(x)
		case int64:
			out[strings.ToLower(k)] = float64(x)
		case float64:
			out[strings.ToLower(k)] = x
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
				out[strings.ToLower(k)] = f
			}
		}
	}
	return out
}

func parseProviderThresholdMap(raw map[string]any) map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	for provider, v := range raw {
		// Legacy keys may use aliases or tool names ("mmx", "antigravity",
		// "claude-code"); canonicalize so lookups by UsageResult.Provider
		// match.
		key := strings.ToLower(provider)
		if canonical, ok := usage.CanonicalProviderName(key); ok {
			key = canonical
		}
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		out[key] = parseThresholdMap(m)
	}
	return out
}

func buildAlertConfigFromViper(enabled bool) notify.UsageAlertConfig {
	var quietUntil time.Time
	if raw := strings.TrimSpace(viper.GetString("usage_alert_quiet_until")); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			quietUntil = parsed
		}
	}
	cfg := notify.UsageAlertConfig{
		Enabled:           enabled,
		ThresholdPct:      viper.GetFloat64("usage_alert_threshold_percent"),
		CooldownMinutes:   viper.GetInt("usage_alert_cooldown_minutes"),
		StatePath:         viper.GetString("usage_alert_state_path"),
		QuietUntil:        quietUntil,
		GlobalThresholds:  parseThresholdMap(viper.GetStringMap("usage_alert_thresholds")),
		ProviderThreshold: parseProviderThresholdMap(viper.GetStringMap("usage_alert_provider_thresholds")),
	}
	if cfg.GlobalThresholds == nil {
		cfg.GlobalThresholds = map[string]float64{}
	}
	if _, ok := cfg.GlobalThresholds["default"]; !ok && cfg.ThresholdPct > 0 {
		cfg.GlobalThresholds["default"] = cfg.ThresholdPct
	}
	return cfg
}

func init() {
	rootCmd.AddCommand(alertCmd)
	alertCmd.AddCommand(alertConfigCmd)
	alertCmd.AddCommand(alertTestCmd)
	alertCmd.AddCommand(alertSnoozeCmd)
	alertConfigCmd.AddCommand(alertConfigShowCmd)
	alertConfigCmd.AddCommand(alertConfigSetCmd)
	alertConfigCmd.AddCommand(alertConfigSetProviderThresholdCmd)
	alertSnoozeCmd.AddCommand(alertSnoozeSetCmd)
	alertSnoozeCmd.AddCommand(alertSnoozeShowCmd)
	alertSnoozeCmd.AddCommand(alertSnoozeClearCmd)

	alertConfigShowCmd.Flags().Bool("json", false, "Output in JSON format")
	alertTestCmd.Flags().String("provider", "codex", "provider name")
	alertTestCmd.Flags().String("window", "5h", "window key (e.g. 5h, 7d, current)")
	alertTestCmd.Flags().Float64("value", 90, "synthetic usage value percent")
	alertTestCmd.Flags().Bool("quiet-now", false, "force quiet timer simulation")
	alertConfigSetProviderThresholdCmd.Flags().String("provider", "", "provider name (empty = interactive select)")

	alertSnoozeSetCmd.Flags().Duration("duration", 2*time.Hour, "snooze duration")
	alertSnoozeSetCmd.Flags().String("provider", "", "provider scope")
	alertSnoozeSetCmd.Flags().String("window", "", "window scope")
	alertSnoozeClearCmd.Flags().String("provider", "", "provider scope")
	alertSnoozeClearCmd.Flags().String("window", "", "window scope")
}
