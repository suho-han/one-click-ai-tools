package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func parseWatchLines(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var payloads []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			t.Fatalf("watch line is not valid JSON: %v\n%s", err, line)
		}
		payloads = append(payloads, payload)
	}
	return payloads
}

func TestRunUsageWatchStreamsNDJSONAndExitsOnEOF(t *testing.T) {
	fetches := 0
	stdout := bytes.Buffer{}
	stderr := bytes.Buffer{}
	err := runUsageWatch(t.Context(), usageCmd, usageWatchOptions{
		interval:  0,
		noHistory: true,
		noTrend:   true,
		noAlerts:  true,
		stdin:     strings.NewReader("refresh\nignored\nrefresh\n"),
		stdout:    &stdout,
		stderr:    &stderr,
		fetch: func(ctx context.Context) ([]usage.UsageResult, error) {
			fetches++
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Unit: "percent", Used: "42"}}, nil
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	if fetches != 3 {
		t.Fatalf("fetches = %d, want 3 (initial + two refresh lines)", fetches)
	}
	payloads := parseWatchLines(t, stdout.String())
	if len(payloads) != 3 {
		t.Fatalf("emitted %d snapshots, want 3\n%s", len(payloads), stdout.String())
	}
	for i, payload := range payloads {
		results, ok := payload["results"].([]any)
		if !ok || len(results) != 1 {
			t.Fatalf("snapshot %d missing results: %#v", i, payload)
		}
		row := results[0].(map[string]any)
		if row["provider"] != "codex" || row["used"] != "42" {
			t.Fatalf("snapshot %d row = %#v", i, row)
		}
	}
}

func TestRunUsageWatchAlertsUseSeparateCadence(t *testing.T) {
	base := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	clock := base
	fetches := 0
	alerts := 0
	err := runUsageWatch(t.Context(), usageCmd, usageWatchOptions{
		interval:      0,
		alertInterval: 5 * time.Minute,
		noHistory:     true,
		noTrend:       true,
		stdin:         strings.NewReader("refresh\nrefresh\nrefresh\n"),
		stdout:        io.Discard,
		now:           func() time.Time { return clock },
		fetch: func(ctx context.Context) ([]usage.UsageResult, error) {
			fetches++
			switch fetches {
			case 1:
				clock = base
			case 2:
				clock = base.Add(2 * time.Minute)
			case 3:
				clock = base.Add(6 * time.Minute)
			case 4:
				clock = base.Add(7 * time.Minute)
			}
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Unit: "percent", Used: "10"}}, nil
		},
		alert: func(cmd *cobra.Command, results []usage.UsageResult, force bool) {
			alerts++
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	if fetches != 4 {
		t.Fatalf("fetches = %d, want 4", fetches)
	}
	if alerts != 2 {
		t.Fatalf("alerts = %d, want 2 (t=0 and t=6m)", alerts)
	}
}

func TestRunUsageWatchNoAlertsSkipsAlertEvaluation(t *testing.T) {
	alerts := 0
	err := runUsageWatch(t.Context(), usageCmd, usageWatchOptions{
		interval:  0,
		noHistory: true,
		noTrend:   true,
		noAlerts:  true,
		stdin:     strings.NewReader(""),
		stdout:    io.Discard,
		fetch: func(ctx context.Context) ([]usage.UsageResult, error) {
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Used: "1"}}, nil
		},
		alert: func(cmd *cobra.Command, results []usage.UsageResult, force bool) {
			alerts++
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	if alerts != 0 {
		t.Fatalf("alerts = %d, want 0 with noAlerts", alerts)
	}
}

func TestRunUsageWatchRefreshesOnIntervalAndStopsOnCancel(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stdout := bytes.Buffer{}
	fetches := 0
	err := runUsageWatch(ctx, usageCmd, usageWatchOptions{
		interval:  10 * time.Millisecond,
		noHistory: true,
		noTrend:   true,
		noAlerts:  true,
		stdin:     reader,
		stdout:    &stdout,
		fetch: func(ctx context.Context) ([]usage.UsageResult, error) {
			fetches++
			if fetches == 3 {
				cancel()
			}
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Used: "1"}}, nil
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	if fetches < 3 {
		t.Fatalf("fetches = %d, want at least 3 (initial + ticker)", fetches)
	}
	if lines := strings.Count(strings.TrimSpace(stdout.String()), "\n") + 1; lines < 3 {
		t.Fatalf("emitted %d snapshots, want at least 3\n%s", lines, stdout.String())
	}
}

func TestRunUsageWatchReloadsConfigBeforeEachFetch(t *testing.T) {
	var events []string
	err := runUsageWatch(t.Context(), usageCmd, usageWatchOptions{
		interval:  0,
		noHistory: true,
		noTrend:   true,
		noAlerts:  true,
		stdin:     strings.NewReader("refresh\nrefresh\n"),
		stdout:    io.Discard,
		reloadConfig: func() error {
			events = append(events, "reload")
			return nil
		},
		fetch: func(context.Context) ([]usage.UsageResult, error) {
			events = append(events, "fetch")
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Used: "1"}}, nil
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	want := "reload,fetch,reload,fetch,reload,fetch"
	if got := strings.Join(events, ","); got != want {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestRunUsageWatchConfigReloadFailureKeepsStreaming(t *testing.T) {
	fetches := 0
	stderr := bytes.Buffer{}
	err := runUsageWatch(t.Context(), usageCmd, usageWatchOptions{
		interval:  0,
		noHistory: true,
		noTrend:   true,
		noAlerts:  true,
		stdin:     strings.NewReader("refresh\n"),
		stdout:    io.Discard,
		stderr:    &stderr,
		reloadConfig: func() error {
			return errors.New("invalid yaml")
		},
		fetch: func(context.Context) ([]usage.UsageResult, error) {
			fetches++
			return []usage.UsageResult{{Provider: "codex", Status: "ok", Used: "1"}}, nil
		},
	})
	if err != nil {
		t.Fatalf("runUsageWatch returned error: %v", err)
	}
	if fetches != 2 {
		t.Fatalf("fetches = %d, want 2 with failed reloads", fetches)
	}
	if !strings.Contains(stderr.String(), "watch config reload failed") {
		t.Fatalf("stderr = %q, want config reload warning", stderr.String())
	}
}

func TestReloadUsageWatchConfigPicksUpFileChanges(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("usage_alert_threshold_percent: 70\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	viper.SetConfigFile(path)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatalf("initial config read: %v", err)
	}

	if err := os.WriteFile(path, []byte("usage_alert_threshold_percent: 85\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := reloadUsageWatchConfig(); err != nil {
		t.Fatalf("reloadUsageWatchConfig returned error: %v", err)
	}
	if got := viper.GetFloat64("usage_alert_threshold_percent"); got != 85 {
		t.Fatalf("threshold after reload = %v, want 85", got)
	}

	// A malformed file must not wipe the last good config.
	if err := os.WriteFile(path, []byte(":\ninvalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := reloadUsageWatchConfig(); err == nil {
		t.Fatal("expected parse error for malformed config")
	}
	if got := viper.GetFloat64("usage_alert_threshold_percent"); got != 85 {
		t.Fatalf("threshold after failed reload = %v, want previous value 85", got)
	}
}

func TestReloadUsageWatchConfigAfterAlertMigration(t *testing.T) {
	viperResetForTest(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := reloadUsageWatchConfig(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want, sevenDays float64) {
		t.Helper()
		got := parseThresholdMap(viper.GetStringMap("usage_alert_thresholds"))
		if got["default"] != want || got["7d"] != sevenDays {
			t.Fatalf("thresholds = %v, want default %v and 7d %v", got, want, sevenDays)
		}
	}
	viper.SetConfigFile(path)
	write("usage_alert_threshold_percent: 90\nusage_alert_thresholds:\n  default: 80\n  7d: 70\n")
	check(90, 70)
	write("usage_alert_threshold_percent: 95\nusage_alert_thresholds:\n  default: 80\n  7d: 75\n")
	check(95, 75)
	write("config_version: 2\nusage_alert_threshold_percent: 60\nusage_alert_thresholds:\n  default: 60\n  7d: 65\n")
	check(60, 65)
}

func TestUsageCommandWatchRequiresJSON(t *testing.T) {
	usageFlagSetter(t, "--watch")(t)
	if err := usageCmd.RunE(usageCmd, nil); err == nil || !strings.Contains(err.Error(), "--watch requires --json") {
		t.Fatalf("expected --watch --json validation error, got %v", err)
	}
}
