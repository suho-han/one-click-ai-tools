package notify

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestWindowsNotificationPassesPayloadViaEnvironment(t *testing.T) {
	title := `title"; Start-Process calc; "`
	message := "$(whoami) `calc` \"quoted\"\nnext"
	cmd := windowsNotificationCmd(context.Background(), title, message)
	if len(cmd.Args) < 3 {
		t.Fatalf("args = %q", cmd.Args)
	}
	script := cmd.Args[len(cmd.Args)-1]
	if strings.Contains(script, title) || strings.Contains(script, message) {
		t.Fatalf("payload interpolated into PowerShell script: %q", script)
	}
	env := map[string]string{}
	for _, entry := range cmd.Env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			env[key] = value
		}
	}
	if env["OCT_NOTIFY_TITLE"] != title || env["OCT_NOTIFY_MESSAGE"] != message {
		t.Fatalf("payload env = %q / %q", env["OCT_NOTIFY_TITLE"], env["OCT_NOTIFY_MESSAGE"])
	}
}

func TestAppleScriptStringLiteral(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "oct usage alert", `"oct usage alert"`},
		{"quotes and backslash", `[HIGH] codex "5h" \ usage`, `"[HIGH] codex \"5h\" \\ usage"`},
		{"newlines and tabs", "line1\nline2\r\tend", `"line1\nline2\r\tend"`},
		{"not shell interpolation", "$(rm -rf /)", `"$(rm -rf /)"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := appleScriptStringLiteral(tt.in); got != tt.want {
				t.Fatalf("appleScriptStringLiteral(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestOverThresholdKeys(t *testing.T) {
	r := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "82.5",
		Buckets: map[string]string{
			"5h": "90",
			"7d": "75",
		},
	}
	cfg := normalizeConfig(UsageAlertConfig{
		Enabled:          true,
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 80, "7d": 70},
	})
	hits := overThresholdKeys(r, cfg)
	if len(hits) != 3 {
		t.Fatalf("expected 3 hits, got %d", len(hits))
	}
}

func TestThresholdPriority(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 80, "5h": 85},
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"default": 88, "5h": 92},
		},
	})
	if v := thresholdFor(cfg, "codex", "5h"); v != 92 {
		t.Fatalf("expected provider window threshold 92, got %.1f", v)
	}
	if v := thresholdFor(cfg, "codex", "7d"); v != 88 {
		t.Fatalf("expected provider default threshold 88, got %.1f", v)
	}
	if v := thresholdFor(cfg, "claude", "5h"); v != 85 {
		t.Fatalf("expected global window threshold 85, got %.1f", v)
	}
}

func TestCooldownStatePersistence(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := alertState{LastSent: map[string]time.Time{"claude:current": time.Now()}, LastThreshold: map[string]float64{"claude:current": 80}, SnoozedUntil: map[string]time.Time{"global": time.Now().Add(1 * time.Hour)}}
	if err := saveState(statePath, st); err != nil {
		t.Fatalf("saveState failed: %v", err)
	}
	loaded, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState failed: %v", err)
	}
	if len(loaded.LastSent) != 1 {
		t.Fatalf("expected one key in state, got %d", len(loaded.LastSent))
	}
	if loaded.LastThreshold["claude:current"] != 80 {
		t.Fatalf("expected threshold in state")
	}
}

func TestMaybeSendUsageAlertsWithQuietTimerAndEscalation(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	base := time.Date(2026, 5, 9, 1, 0, 0, 0, time.UTC)
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		QuietUntil:      base.Add(4 * time.Hour),
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"5h": 85, "default": 80},
		},
	}

	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "86", Buckets: map[string]string{"5h": "86"}}}
	// quiet timer running -> suppress (<95)
	nowQuiet := base
	if err := MaybeSendUsageAlerts(results, cfg, nowQuiet); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected no notifications during quiet timer")
	}

	// timer expired -> send once
	now := base.Add(5 * time.Hour)
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount == 0 {
		t.Fatalf("expected notification after quiet hours")
	}
	baseCount := notifyCount

	// same threshold within cooldown -> no send
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != baseCount {
		t.Fatalf("expected no duplicate notification in cooldown")
	}

	// escalated threshold (95) within cooldown -> send
	resultsEsc := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "96", Buckets: map[string]string{"5h": "96"}}}
	cfg.ProviderThreshold["codex"]["5h"] = 95
	if err := MaybeSendUsageAlerts(resultsEsc, cfg, now.Add(20*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != baseCount+1 {
		t.Fatalf("expected escalation notification within cooldown")
	}
}

func TestMaybeSendUsageAlertsConcurrentWritersKeepState(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyFn = func(title, message string) error { return nil }

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}

	const writers = 8
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			result := usage.UsageResult{
				Provider: fmt.Sprintf("provider-%d", n),
				Unit:     "percent",
				Used:     "90",
				Buckets:  map[string]string{"5h": "90"},
			}
			if err := MaybeSendUsageAlerts([]usage.UsageResult{result}, cfg, time.Now()); err != nil {
				t.Errorf("writer %d: %v", n, err)
			}
		}(i)
	}
	wg.Wait()

	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState after concurrent writers: %v", err)
	}
	providers := map[string]bool{}
	for key := range st.LastSent {
		providers[strings.SplitN(key, ":", 2)[0]] = true
	}
	if len(providers) != writers {
		t.Fatalf("expected %d providers recorded, got %d (lost updates)", writers, len(providers))
	}
	entries, err := os.ReadDir(filepath.Dir(statePath))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func TestSnoozeSuppression(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}
	now := time.Now()
	if err := SetSnooze(statePath, "", "", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}

	// Snooze suppresses every alert — there is no critical priority that
	// bypasses it anymore.
	belowCrit := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "96", Buckets: map[string]string{"5h": "96"}}}
	if err := MaybeSendUsageAlerts(belowCrit, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected snooze suppression below critical")
	}

	extreme := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "99", Buckets: map[string]string{"5h": "99"}}}
	if err := MaybeSendUsageAlerts(extreme, cfg, now.Add(1*time.Minute)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected snooze to suppress 99%% too (critical bypass removed)")
	}
}

func TestAlertPriority(t *testing.T) {
	// Hits only exist at or over their threshold, so the escalation is
	// exhaustion: over-threshold values are normal, 100% is high.
	if p := computeAlertPriority(92); p != alertPriorityNormal {
		t.Fatalf("expected normal for over-threshold but not exhausted, got %s", p)
	}
	if p := computeAlertPriority(100); p != alertPriorityHigh {
		t.Fatalf("expected high at 100%%, got %s", p)
	}
	if p := computeAlertPriority(105.5); p != alertPriorityHigh {
		t.Fatalf("expected high past exhaustion, got %s", p)
	}
}

func TestMaybeSendUsageAlertsMessageIncludesPriorityLabel(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	captured := ""
	notifyFn = func(title, message string) error {
		captured = message
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"5h": 90},
		},
	}
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "92", Buckets: map[string]string{"5h": "92"}}}
	if err := MaybeSendUsageAlerts(results, cfg, time.Now()); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if !strings.Contains(captured, "[NORMAL]") {
		t.Fatalf("expected [NORMAL] label for a value over the threshold but below 100%%, got %q", captured)
	}

	// A window at 100% escalates the label to high (past the cooldown so the
	// earlier 92% send does not suppress it).
	captured = ""
	results = []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "100", Buckets: map[string]string{"5h": "100"}}}
	if err := MaybeSendUsageAlerts(results, cfg, time.Now().Add(3*time.Hour)); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if !strings.Contains(captured, "[HIGH]") {
		t.Fatalf("expected [HIGH] label at 100%%, got %q", captured)
	}
}

func TestCleanupExpiredSnooze(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		"global":              now.Add(-1 * time.Minute),
		"provider:codex":      now.Add(10 * time.Minute),
		"window:5h":           now.Add(-2 * time.Minute),
		"provider:x:window:y": now.Add(5 * time.Minute),
	}}
	changed := cleanupExpiredSnooze(&st, now)
	if !changed {
		t.Fatalf("expected cleanup to report changes")
	}
	if _, ok := st.SnoozedUntil["global"]; ok {
		t.Fatalf("expected expired global snooze removed")
	}
	if _, ok := st.SnoozedUntil["window:5h"]; ok {
		t.Fatalf("expected expired window snooze removed")
	}
	if _, ok := st.SnoozedUntil["provider:codex"]; !ok {
		t.Fatalf("expected active provider snooze to remain")
	}
}

func TestThresholdPriority_WindowFallbackToGlobalDefault(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		ThresholdPct:     80,
		GlobalThresholds: map[string]float64{"default": 81},
		ProviderThreshold: map[string]map[string]float64{
			"codex": {"7d": 93},
		},
	})

	if got := thresholdFor(cfg, "codex", "5h"); got != 81 {
		t.Fatalf("expected fallback to global default 81 for missing codex/5h, got %.1f", got)
	}
}

func TestSnoozeScopeSpecificity(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		snoozeKey("codex", "5h"): now.Add(1 * time.Hour),
	}}

	if !isSnoozed(st, "codex", "5h", now) {
		t.Fatalf("expected codex/5h to be snoozed")
	}
	if isSnoozed(st, "codex", "7d", now) {
		t.Fatalf("expected codex/7d not to be snoozed by codex/5h key")
	}
	if isSnoozed(st, "claude", "5h", now) {
		t.Fatalf("expected claude/5h not to be snoozed by codex/5h key")
	}
}

func TestSnoozeWindowScopeAppliesAcrossProviders(t *testing.T) {
	now := time.Now()
	st := alertState{SnoozedUntil: map[string]time.Time{
		snoozeKey("", "5h"): now.Add(1 * time.Hour),
	}}
	if !isSnoozed(st, "codex", "5h", now) {
		t.Fatalf("expected window snooze to apply for codex/5h")
	}
	if !isSnoozed(st, "claude", "5h", now) {
		t.Fatalf("expected window snooze to apply for claude/5h")
	}
	if isSnoozed(st, "codex", "7d", now) {
		t.Fatalf("expected window snooze not to apply to 7d")
	}
}

func TestQuietAndSnoozeSuppressHighValues(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	now := time.Now()
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
		QuietUntil:      now.Add(1 * time.Hour),
	}

	if err := SetSnooze(statePath, "", "", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}
	// Quiet timer and snooze now suppress everything — the removed critical
	// priority no longer bypasses either one.
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "98", Buckets: map[string]string{"5h": "98"}}}
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
	if notifyCount != 0 {
		t.Fatalf("expected quiet+snooze to suppress 98%% (critical bypass removed)")
	}
}

func TestCooldownAndSnooze_NoDuplicateSends(t *testing.T) {
	origNotify := notifyFn
	defer func() { notifyFn = origNotify }()
	notifyCount := 0
	notifyFn = func(title, message string) error {
		notifyCount++
		return nil
	}

	statePath := filepath.Join(t.TempDir(), "state.json")
	cfg := UsageAlertConfig{
		Enabled:         true,
		ThresholdPct:    80,
		CooldownMinutes: 120,
		StatePath:       statePath,
	}

	now := time.Now()
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Used: "90", Buckets: map[string]string{"5h": "90"}}}
	if err := MaybeSendUsageAlerts(results, cfg, now); err != nil {
		t.Fatalf("first send failed: %v", err)
	}
	// Used mirrors the 5h bucket, so the mirrored "current" key is deduped
	// away and one number produces one notification.
	if notifyCount != 1 {
		t.Fatalf("expected 1 alert for the mirrored 5h value, got %d", notifyCount)
	}

	if err := SetSnooze(statePath, "codex", "5h", now.Add(1*time.Hour)); err != nil {
		t.Fatalf("SetSnooze failed: %v", err)
	}
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(10*time.Minute)); err != nil {
		t.Fatalf("second send failed: %v", err)
	}
	if notifyCount != 1 {
		t.Fatalf("expected no duplicate sends within cooldown with snooze, got %d", notifyCount)
	}
}

func TestOverThresholdKeys_SkipsCurrentMirroredFromBucket(t *testing.T) {
	cfg := normalizeConfig(UsageAlertConfig{
		Enabled:      true,
		ThresholdPct: 80,
	})

	// Used mirrors the 5h bucket: one hit, not two.
	mirrored := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "90",
		Buckets:  map[string]string{"5h": "90", "7d": "60"},
	}
	if hits := overThresholdKeys(mirrored, cfg); len(hits) != 1 || hits[0].Window != "5h" {
		t.Fatalf("hits = %+v, want only the 5h bucket", hits)
	}

	// A Used value of its own still alerts on "current".
	distinct := usage.UsageResult{
		Provider: "claude-code",
		Unit:     "percent",
		Used:     "82.5",
		Buckets:  map[string]string{"5h": "90", "7d": "60"},
	}
	hits := overThresholdKeys(distinct, cfg)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v, want current and 5h", hits)
	}
	windows := map[string]bool{}
	for _, h := range hits {
		windows[h.Window] = true
	}
	if !windows["current"] || !windows["5h"] {
		t.Fatalf("windows = %v, want current and 5h", windows)
	}
}

func TestThresholdForCanonicalizesAliases(t *testing.T) {
	cfg := UsageAlertConfig{
		ProviderThreshold: map[string]map[string]float64{
			// Stored under the tool binary name the config UI writes.
			"minimax": {"default": 90},
		},
		GlobalThresholds: map[string]float64{"default": 80},
	}
	// A threshold saved via "mmx" (alias) must be found by the fetcher's
	// canonical provider name and vice versa.
	if got := thresholdFor(cfg, "mmx", "default"); got != 90 {
		t.Errorf("thresholdFor(mmx) = %v, want 90", got)
	}
	if got := thresholdFor(cfg, "minimax", "default"); got != 90 {
		t.Errorf("thresholdFor(minimax) = %v, want 90", got)
	}
}

func TestCorruptAlertStateIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_, getErr := GetSnooze(path)
	for i, err := range []error{getErr, MaybeSendUsageAlerts(nil, UsageAlertConfig{Enabled: true, StatePath: path}, now), ClearSnooze(path, "codex", "5h"), SetSnooze(path, "codex", "5h", now)} {
		if err == nil {
			t.Errorf("operation %d ignored invalid state", i)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{broken" {
		t.Fatalf("changed corrupt state: %s %v", b, err)
	}
}

func TestPartialNotificationFailureOnlyRetriesFailedWindow(t *testing.T) {
	old := notifyFn
	t.Cleanup(func() { notifyFn = old })
	calls := 0
	notifyFn = func(title, message string) error {
		calls++
		if calls == 1 {
			return fmt.Errorf("delivery failed")
		}
		return nil
	}
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json"), ThresholdPct: 80}
	results := []usage.UsageResult{{Provider: "codex", Unit: "percent", Buckets: map[string]string{"5h": "91", "7d": "95"}}}
	now := time.Now()
	if err := MaybeSendUsageAlerts(results, cfg, now); err == nil || !strings.Contains(err.Error(), "delivery failed") || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	if err := MaybeSendUsageAlerts(results, cfg, now.Add(time.Minute)); err != nil || calls != 3 {
		t.Fatalf("retry calls=%d err=%v", calls, err)
	}
}

// countNotifications swaps the OS notifier for a recorder for one test.
func countNotifications(t *testing.T) *[]string {
	t.Helper()
	old := notifyFn
	t.Cleanup(func() { notifyFn = old })
	sent := &[]string{}
	notifyFn = func(title, message string) error {
		*sent = append(*sent, message)
		return nil
	}
	return sent
}

func percentResult(provider, value string) usage.UsageResult {
	return usage.UsageResult{Provider: provider, Status: "ok", Unit: "percent", Used: value, Buckets: map[string]string{"5h": value}}
}

func alertStep(t *testing.T, cfg UsageAlertConfig, r usage.UsageResult, now time.Time) {
	t.Helper()
	if err := MaybeSendUsageAlerts([]usage.UsageResult{r}, cfg, now); err != nil {
		t.Fatalf("MaybeSendUsageAlerts failed: %v", err)
	}
}

// resultNames pairs the names fetchers report with the registry names the CLI
// stores snoozes under.
var resultNames = map[string]string{"claude-code": "claude", "antigravity": "agy", "cursor": "cursor-agent"}

func TestProviderSnoozeAppliesToFetcherResultNames(t *testing.T) {
	for result, registry := range resultNames {
		for _, window := range []string{"", "5h"} {
			// The key forms on disk: registry name (what the CLI writes) and
			// result name (written by callers that did not canonicalize).
			for _, stored := range []string{registry, result} {
				t.Run(result+"/"+stored+"/"+window, func(t *testing.T) {
					sent := countNotifications(t)
					now := time.Now()
					path := filepath.Join(t.TempDir(), "state.json")
					key := "provider:" + stored
					if window != "" {
						key += ":window:" + window
					}
					if err := saveState(path, alertState{SnoozedUntil: map[string]time.Time{key: now.Add(time.Hour)}}); err != nil {
						t.Fatal(err)
					}
					alertStep(t, UsageAlertConfig{Enabled: true, StatePath: path}, percentResult(result, "90"), now)
					if len(*sent) != 0 {
						t.Fatalf("snooze %q ignored for result %q: %v", key, result, *sent)
					}
				})
			}
		}
	}
}

func TestSetAndClearSnoozeCoverEveryNameForm(t *testing.T) {
	for result, registry := range resultNames {
		t.Run(result, func(t *testing.T) {
			now := time.Now()
			path := filepath.Join(t.TempDir(), "state.json")
			legacy := "provider:" + result + ":window:5h"
			if err := saveState(path, alertState{SnoozedUntil: map[string]time.Time{legacy: now.Add(3 * time.Hour)}}); err != nil {
				t.Fatal(err)
			}
			// Setting again replaces the legacy form instead of leaving it behind.
			if err := SetSnooze(path, result, "5h", now.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			got, err := GetSnooze(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got["provider:"+registry+":window:5h"]; !ok || len(got) != 1 {
				t.Fatalf("snoozes = %v, want only the registry-name key", got)
			}

			// The CLI clears by registry name; that must remove legacy keys too.
			if err := saveState(path, alertState{SnoozedUntil: map[string]time.Time{legacy: now.Add(time.Hour), "provider:codex": now.Add(time.Hour)}}); err != nil {
				t.Fatal(err)
			}
			if err := ClearSnooze(path, registry, "5h"); err != nil {
				t.Fatal(err)
			}
			got, err = GetSnooze(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got["provider:codex"]; !ok || len(got) != 1 {
				t.Fatalf("snoozes = %v, want only provider:codex left", got)
			}
		})
	}
}

func TestExhaustionAlertsOnceMoreWithinCooldown(t *testing.T) {
	for result := range resultNames {
		t.Run(result, func(t *testing.T) {
			sent := countNotifications(t)
			cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
			now := time.Now()
			alertStep(t, cfg, percentResult(result, "85"), now)
			alertStep(t, cfg, percentResult(result, "100"), now.Add(10*time.Minute))
			if len(*sent) != 2 || !strings.Contains((*sent)[1], "[HIGH]") {
				t.Fatalf("want a second, HIGH alert at 100%%, got %v", *sent)
			}
			alertStep(t, cfg, percentResult(result, "100"), now.Add(20*time.Minute))
			alertStep(t, cfg, percentResult(result, "99"), now.Add(30*time.Minute))
			alertStep(t, cfg, percentResult(result, "100"), now.Add(40*time.Minute))
			if len(*sent) != 2 {
				t.Fatalf("100%% must alert once per cooldown, got %v", *sent)
			}
		})
	}
}

func TestCooldownClearsWhenUsageDrops(t *testing.T) {
	for result := range resultNames {
		t.Run(result, func(t *testing.T) {
			sent := countNotifications(t)
			cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
			now := time.Now()
			alertStep(t, cfg, percentResult(result, "90"), now)
			// Just inside the margin (threshold 80, margin 5): still armed.
			alertStep(t, cfg, percentResult(result, "75.1"), now.Add(5*time.Minute))
			alertStep(t, cfg, percentResult(result, "90"), now.Add(8*time.Minute))
			if len(*sent) != 1 {
				t.Fatalf("a shallow dip cleared the cooldown: %v", *sent)
			}
			alertStep(t, cfg, percentResult(result, "75"), now.Add(10*time.Minute))
			alertStep(t, cfg, percentResult(result, "90"), now.Add(20*time.Minute))
			if len(*sent) != 2 {
				t.Fatalf("want a new alert after usage dropped, got %v", *sent)
			}
		})
	}
}

func TestCooldownKeptWithoutAMeasuredDrop(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
	now := time.Now()
	alertStep(t, cfg, percentResult("claude-code", "95"), now)
	// Failed fetches, placeholder rows and a decrease that stays over the
	// threshold are not drops.
	for i, r := range []usage.UsageResult{
		{Provider: "claude-code", Status: "error", Unit: "percent", Used: "n/a"},
		{Provider: "claude-code", Status: "error", Unit: "percent", Used: "0"},
		{Provider: "claude-code", Status: "warn", Unit: "percent", Used: "0"},
		{Provider: "claude-code", Status: "error"},
		percentResult("claude-code", "85"),
		percentResult("claude-code", "95"),
	} {
		alertStep(t, cfg, r, now.Add(time.Duration(i+1)*time.Minute))
	}
	if len(*sent) != 1 {
		t.Fatalf("want the cooldown kept, got %v", *sent)
	}
}

func TestCooldownClearsAfterWindowReset(t *testing.T) {
	for result := range resultNames {
		t.Run(result, func(t *testing.T) {
			sent := countNotifications(t)
			cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
			now := time.Now()
			withReset := func(reset time.Time) usage.UsageResult {
				r := percentResult(result, "90")
				r.BucketResets = map[string]string{"5h": reset.Format(time.RFC3339)}
				return r
			}
			alertStep(t, cfg, withReset(now.Add(time.Hour)), now)
			// Stale data still naming the elapsed reset is not a new window.
			alertStep(t, cfg, withReset(now.Add(time.Hour)), now.Add(90*time.Minute))
			if len(*sent) != 1 {
				t.Fatalf("stale reset time must keep the cooldown, got %v", *sent)
			}
			alertStep(t, cfg, withReset(now.Add(7*time.Hour)), now.Add(2*time.Hour))
			alertStep(t, cfg, withReset(now.Add(7*time.Hour)), now.Add(150*time.Minute))
			if len(*sent) != 2 {
				t.Fatalf("want exactly one new alert in the new window, got %v", *sent)
			}
		})
	}
}

func TestMissingResetTimeKeepsRecordedReset(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json"), CooldownMinutes: 24 * 60}
	now := time.Now()
	result := func(used string, reset time.Time) usage.UsageResult {
		r := percentResult("codex", used)
		if !reset.IsZero() {
			r.BucketResets = map[string]string{"5h": reset.Format(time.RFC3339)}
		}
		return r
	}
	alertStep(t, cfg, result("90", now.Add(time.Hour)), now)
	alertStep(t, cfg, result("100", time.Time{}), now.Add(10*time.Minute))
	alertStep(t, cfg, result("90", now.Add(7*time.Hour)), now.Add(2*time.Hour))
	if len(*sent) != 3 {
		t.Fatalf("want an alert at 90%%, at 100%% and in the new window, got %v", *sent)
	}
}

// copilotQuotaResult has the shape fetchCopilotQuotaUsage returns: Used and
// Limit are AIC counts, the percentage lives in the quota bucket.
func copilotQuotaResult(used, pct string) usage.UsageResult {
	return usage.UsageResult{Provider: "copilot", Status: "ok", Unit: "AIC", Used: used, Limit: "300", Buckets: map[string]string{"quota": pct}}
}

func TestCopilotQuotaAlerts(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
	now := time.Now()
	alertStep(t, cfg, copilotQuotaResult("150", "50.0"), now)
	if len(*sent) != 0 {
		t.Fatalf("an AIC count must not be read as a percentage, got %v", *sent)
	}
	alertStep(t, cfg, copilotQuotaResult("270", "90.0"), now)
	if len(*sent) != 1 || !strings.Contains((*sent)[0], "copilot quota usage 90.0%") {
		t.Fatalf("want one quota alert at 90%%, got %v", *sent)
	}
}

func TestNonPercentUnitsWithoutQuotaStaySilent(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
	for _, r := range []usage.UsageResult{
		{Provider: "openrouter", Status: "ok", Unit: "USD", Used: "95.00", Limit: "100.00", Buckets: map[string]string{"7d": "95.00", "1m": "120.00"}},
		{Provider: "cursor", Status: "ok", Unit: "requests", Used: "450", Limit: "500", Buckets: map[string]string{"gpt-4": "450"}},
		{Provider: "copilot", Status: "ok", Unit: "AIC", Used: "270", Limit: "n/a"},
	} {
		alertStep(t, cfg, r, time.Now())
	}
	if len(*sent) != 0 {
		t.Fatalf("unexpected alerts: %v", *sent)
	}
}

func TestPlaceholderUsedDoesNotClearCurrentCooldown(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
	now := time.Now()
	row := func(status, used string) usage.UsageResult {
		return usage.UsageResult{Provider: "cursor", Status: status, Unit: "percent", Used: used}
	}
	alertStep(t, cfg, row("ok", "90"), now)
	alertStep(t, cfg, row("warn", "0"), now.Add(time.Minute))
	alertStep(t, cfg, row("ok", "90"), now.Add(2*time.Minute))
	if len(*sent) != 1 {
		t.Fatalf("a warn placeholder cleared the cooldown: %v", *sent)
	}
	alertStep(t, cfg, row("ok", "10"), now.Add(3*time.Minute))
	alertStep(t, cfg, row("ok", "90"), now.Add(4*time.Minute))
	if len(*sent) != 2 {
		t.Fatalf("want a new alert after a measured drop, got %v", *sent)
	}
}

func TestFlappingAtThresholdDoesNotRealert(t *testing.T) {
	sent := countNotifications(t)
	cfg := UsageAlertConfig{Enabled: true, StatePath: filepath.Join(t.TempDir(), "state.json")}
	now := time.Now()
	for i, value := range []string{"80.1", "79.9", "80.1", "79.9", "80.1"} {
		alertStep(t, cfg, percentResult("claude-code", value), now.Add(time.Duration(i)*time.Minute))
	}
	if len(*sent) != 1 {
		t.Fatalf("want one alert while hovering at the threshold, got %v", *sent)
	}
}
