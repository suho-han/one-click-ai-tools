package usage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNoDataIsNotZeroPercentUsed(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(name, home)
	}
	for _, name := range []string{"CODEX_HOME", "CLAUDE_API_TOKEN", "OPENCODE_API_KEY"} {
		t.Setenv(name, "")
	}
	isolateUsageScanCaches(t)
	defer mockSecurityCommand(t, "")()
	defer mockClaudeUsageCommand(t, "", os.ErrNotExist)()

	results := []UsageResult{FetchClaudeUsage(t.Context()), FetchOpenCodeUsage(t.Context()), FetchCodexUsage(t.Context()), FetchCopilotLocalUsage(t.Context()), FetchCursorLocalUsage()}
	for _, r := range results {
		if r.Used != "n/a" || r.Status != "warn" || len(r.Buckets) != 0 {
			t.Errorf("%s: used=%q status=%q buckets=%v", r.Provider, r.Used, r.Status, r.Buckets)
		}
	}
	var out bytes.Buffer
	RenderCompactRemaining(&out, results[:3])
	if got := strings.TrimSpace(out.String()); got != "C-? O-? X-?" {
		t.Errorf("compact = %q", got)
	}
}

func TestEndpointOverride(t *testing.T) {
	const name = "OCT_CODEX_USAGE_ENDPOINT"
	for _, tc := range []struct {
		dev, value string
		used       bool
	}{
		{"1", "https://example.com/usage", true},
		{"1", "http://127.0.0.1:8080/usage", true},
		{"1", "http://localhost:8080", true},
		{"1", "http://[::1]:8080", true},
		{"1", "http://example.com/usage", false},
		{"1", "http://localhost.example.com", false},
		{"1", "file:///tmp/usage", false},
		{"", "https://example.com/usage", false},
		{"0", "http://127.0.0.1:8080/usage", false},
	} {
		t.Setenv(devEndpointsEnv, tc.dev)
		t.Setenv(name, tc.value)
		if got := endpointOverride(name); (got != "") != tc.used {
			t.Errorf("dev=%q %s: got %q", tc.dev, tc.value, got)
		}
	}
}

func TestClaudeLocalCacheExpires(t *testing.T) {
	home := t.TempDir()
	write := func(fetched time.Time, fiveHourReset string) {
		body := fmt.Sprintf(`{"cachedUsageUtilization":{"fetchedAtMs":%d,"utilization":{"five_hour":{"utilization":90,"resets_at":%q},"seven_day":{"utilization":40,"resets_at":"2099-01-01T00:00:00Z"}}}}`, fetched.UnixMilli(), fiveHourReset)
		if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(time.Now().Add(-time.Hour), "2020-01-01T00:00:00Z")
	got, ok := fetchClaudeCachedUsage(UsageResult{}, home, "")
	if !ok || got.Used != "40.0" || got.Buckets["5h"] != "" {
		t.Fatalf("a reset window was kept: ok=%v %+v", ok, got)
	}
	write(time.Now().Add(-7*time.Hour), "2099-01-01T00:00:00Z")
	if _, ok := fetchClaudeCachedUsage(UsageResult{}, home, ""); ok {
		t.Fatal("a cache older than the limit was used")
	}
}

func TestCodexLocalWindowsExpire(t *testing.T) {
	now := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	line := func(ts time.Time, primary, secondary string) []byte {
		return []byte(`{"timestamp":"` + ts.Format(time.RFC3339) + `","type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":` + primary + `,"secondary":` + secondary + `}}}`)
	}
	var state codexLocalRateLimits
	check := func(wantWeekly, wantPrimary string) {
		t.Helper()
		if weekly, primary := state.current(now); weekly != wantWeekly || primary != wantPrimary {
			t.Fatalf("got 7d %q 5h %q, want %q %q", weekly, primary, wantWeekly, wantPrimary)
		}
	}
	applyCodexTokenCountLine(line(now.Add(-6*time.Hour), `{"used_percent":90,"window_minutes":300}`, `{"used_percent":40,"window_minutes":10080}`), &state)
	check("40.0", "")
	applyCodexTokenCountLine(line(now.Add(-time.Hour), `{"used_percent":0,"window_minutes":300,"resets_in_seconds":7200}`, `{"used_percent":41,"window_minutes":10080,"resets_at":`+strconv.FormatInt(now.Add(-time.Minute).Unix(), 10)+`}`), &state)
	check("", "0.0")
}

func TestCopilotQuotaCountsForSeverityAndHistory(t *testing.T) {
	r := UsageResult{Provider: "copilot", Status: "ok", Unit: "AIC", Used: "290", Buckets: map[string]string{"quota": "96.7"}}
	if got := UsageSeverity(r); got != "CRIT" {
		t.Errorf("severity = %s", got)
	}
	if got := samplesFromResults([]UsageResult{r}, t0); len(got) != 1 || got[0].Window != "quota" || got[0].Used != 96.7 {
		t.Errorf("samples = %+v", got)
	}
}

func TestHistorySkipsRecentRepeats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	for _, step := range []struct {
		after time.Duration
		used  string
		want  int
	}{{0, "10", 1}, {time.Minute, "10", 1}, {2 * time.Minute, "11", 2}, {8 * time.Minute, "11", 3}} {
		if err := AppendHistory(path, []UsageResult{{Provider: "codex", Unit: "percent", Used: step.used}}, t0.Add(step.after)); err != nil {
			t.Fatal(err)
		}
		if got, _ := LoadHistory(path); len(got) != step.want {
			t.Fatalf("after %s: %d samples, want %d", step.after, len(got), step.want)
		}
	}
}

func TestTrendReadsEpochReset(t *testing.T) {
	result := UsageResult{Provider: "codex", Unit: "percent", Buckets: map[string]string{"5h": "30"}, BucketResets: map[string]string{"5h": strconv.FormatInt(t0.Add(time.Hour).Unix(), 10)}}
	got := ComputeTrends([]HistorySample{sample(t0.Add(-2*time.Hour), 10), sample(t0, 30)}, []UsageResult{result}, t0)
	if got[0] == nil || got[0].EtaAt != "" {
		t.Fatalf("trend = %+v, want no ETA past the reset", got[0])
	}
}

func TestResultsRedactSecretsByShape(t *testing.T) {
	secret := "sk-ant-oat01-" + strings.Repeat("a1B2", 10)
	out, _ := json.Marshal(redactResult(UsageResult{Message: "error: " + secret, SourceDetail: secret, Plan: secret}))
	if strings.Contains(string(out), secret) {
		t.Fatalf("secret kept: %s", out)
	}
}
