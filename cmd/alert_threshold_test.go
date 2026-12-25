package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/notify"
)

func alertConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func alertRun(t *testing.T, cfgPath string, args ...string) string {
	t.Helper()
	viperResetForTest(t)
	var stdout, stderr bytes.Buffer
	if code := runCLI(append([]string{"--config", cfgPath}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("%v: exit %d, stderr %s", args, code, stderr.String())
	}
	return stdout.String()
}

func alertShown(t *testing.T, cfgPath string) notify.UsageAlertConfig {
	t.Helper()
	defer func() { _ = alertConfigShowCmd.Flags().Set("json", "false") }()
	var shown alertConfigReport
	if err := json.Unmarshal([]byte(alertRun(t, cfgPath, "alert", "config", "show", "--json")), &shown); err != nil {
		t.Fatal(err)
	}
	return notify.UsageAlertConfig{
		Enabled:           shown.Enabled,
		ThresholdPct:      shown.ThresholdPercent,
		CooldownMinutes:   shown.CooldownMinutes,
		StatePath:         shown.StatePath,
		GlobalThresholds:  shown.Thresholds,
		ProviderThreshold: shown.ProviderThresholds,
	}
}

func TestAlertThresholdPercentSetsDefaultThreshold(t *testing.T) {
	for name, body := range map[string]string{
		"fresh config": "",
		// What any earlier config write persisted alongside the user's values.
		"persisted default": "usage_alert_threshold_percent: 80\nusage_alert_thresholds:\n  default: 80\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := alertConfigFile(t, body)
			alertRun(t, path, "alert", "config", "set", "threshold_percent", "85")
			if got := alertShown(t, path).GlobalThresholds["default"]; got != 85 {
				t.Fatalf("default threshold = %v, want 85", got)
			}
		})
	}
}

func TestAlertThresholdPercentKeepsExplicitOverrides(t *testing.T) {
	path := alertConfigFile(t, "usage_alert_thresholds:\n  default: 80\n  \"5h\": 90\nusage_alert_provider_thresholds:\n  codex:\n    default: 95\n")
	alertRun(t, path, "alert", "config", "set", "threshold_percent", "85")
	cfg := alertShown(t, path)
	if cfg.GlobalThresholds["default"] != 85 || cfg.GlobalThresholds["5h"] != 90 || cfg.ProviderThreshold["codex"]["default"] != 95 {
		t.Fatalf("thresholds = %v / %v", cfg.GlobalThresholds, cfg.ProviderThreshold)
	}
}

func TestAlertStaleDefaultYieldsToThresholdPercent(t *testing.T) {
	const old = "usage_alert_threshold_percent: 85\nusage_alert_thresholds:\n  default: 80\n  \"5h\": 90\n"
	path := alertConfigFile(t, old)
	if got := alertShown(t, path).GlobalThresholds; got["default"] != 85 || got["5h"] != 90 {
		t.Fatalf("thresholds = %v, want default=85 5h=90", got)
	}
	// An explicit 80 set from now on is kept.
	alertRun(t, path, "alert", "config", "set", "threshold.default", "80")
	if got := alertShown(t, path).GlobalThresholds; got["default"] != 80 || got["5h"] != 90 {
		t.Fatalf("thresholds after set = %v, want default=80 5h=90", got)
	}
}

func TestAlertHandWrittenThresholdPercentApplies(t *testing.T) {
	path := alertConfigFile(t, "usage_alert_threshold_percent: 85\n")
	if got := alertShown(t, path).GlobalThresholds["default"]; got != 85 {
		t.Fatalf("default threshold = %v, want 85", got)
	}
}

// alertConfirmSettings runs the interactive picker's save path with the given
// rows edited.
func alertConfirmSettings(t *testing.T, cfgPath string, edits map[string]string) {
	t.Helper()
	alertRun(t, cfgPath, "alert", "config", "show") // load the config into viper
	model := newAlertSettingsModel(alertSettingsDraftFromViper())
	for i := range model.items {
		if value, ok := edits[model.items[i].key]; ok {
			model.items[i].value = value
		}
	}
	model.done = true
	if err := applyCompletedAlertSettingsModel(model); err != nil {
		t.Fatal(err)
	}
}

func TestAlertPickerThresholdPercentSetsDefaultThreshold(t *testing.T) {
	path := alertConfigFile(t, "")
	alertConfirmSettings(t, path, map[string]string{"threshold_percent": "85"})
	got := alertShown(t, path).GlobalThresholds
	// Untouched window rows stay inherited instead of being pinned.
	if len(got) != 1 || got["default"] != 85 {
		t.Fatalf("thresholds = %v, want only default=85", got)
	}
}

func TestAlertPickerExplicitThresholdsWin(t *testing.T) {
	path := alertConfigFile(t, "usage_alert_threshold_percent: 80\nusage_alert_thresholds:\n  default: 70\n")
	// Saving an unrelated row must not replace the explicit default.
	alertConfirmSettings(t, path, map[string]string{"cooldown_minutes": "30"})
	if got := alertShown(t, path).GlobalThresholds["default"]; got != 70 {
		t.Fatalf("default = %v after unrelated save, want 70", got)
	}
	alertConfirmSettings(t, path, map[string]string{"threshold_percent": "85", "threshold.default": "75", "threshold.5h": "90"})
	got := alertShown(t, path).GlobalThresholds
	if got["default"] != 75 || got["5h"] != 90 {
		t.Fatalf("thresholds = %v, want default=75 5h=90", got)
	}
}

func TestAlertTestLeavesRealAlertStateAlone(t *testing.T) {
	var sent int
	t.Cleanup(notify.SetNotifier(func(title, message string) error {
		sent++
		return nil
	}))
	now := time.Now().UTC().Format(time.RFC3339)
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	seeded := `{"last_sent":{"codex:5h":"` + now + `"},"last_threshold":{"codex:5h":80},"snoozed_until":{"global":"` + later + `"}}`
	for _, tc := range []struct {
		name, state, value string
		wantSent           int
	}{
		{"no state yet", "", "90", 1},
		{"cooldown and snooze on disk", seeded, "90", 1},
		{"low value", seeded, "10", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent = 0
			statePath := filepath.Join(t.TempDir(), "state.json")
			if tc.state != "" {
				if err := os.WriteFile(statePath, []byte(tc.state), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			path := alertConfigFile(t, "usage_alert_state_path: "+filepath.ToSlash(statePath)+"\n")
			alertRun(t, path, "alert", "test", "--provider", "codex", "--window", "5h", "--value", tc.value)
			if sent != tc.wantSent {
				t.Errorf("notifications = %d, want %d", sent, tc.wantSent)
			}
			got, err := os.ReadFile(statePath)
			if tc.state == "" {
				if !os.IsNotExist(err) {
					t.Errorf("alert test created state: %s %v", got, err)
				}
			} else if string(got) != tc.state {
				t.Errorf("alert test changed state: %s", got)
			}
		})
	}
}

func TestAlertUnrelatedWriteKeepsThresholdPercentEffective(t *testing.T) {
	path := alertConfigFile(t, "usage_alert_threshold_percent: 85\n")
	alertRun(t, path, "alert", "config", "set", "enabled", "true")
	if got := alertShown(t, path).GlobalThresholds["default"]; got != 85 {
		data, _ := os.ReadFile(path)
		t.Fatalf("default threshold = %v after an unrelated write, want 85; config:\n%s", got, data)
	}
}
