package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// isolateUsageScanCaches redirects every P1-3 scan cache into a per-test
// directory so tests never read or write the real user cache.
func isolateUsageScanCaches(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	oldCodex := codexScanCachePath
	oldCopilot := copilotScanCachePath
	oldQwen := qwenScanCachePath
	oldCursorPlan := cursorPlanCachePath
	oldCursorWorkspace := cursorWorkspaceScanCachePath
	t.Cleanup(func() {
		codexScanCachePath = oldCodex
		copilotScanCachePath = oldCopilot
		qwenScanCachePath = oldQwen
		cursorPlanCachePath = oldCursorPlan
		cursorWorkspaceScanCachePath = oldCursorWorkspace
	})

	codexScanCachePath = func() string { return filepath.Join(dir, "codex-scan-cache.json") }
	copilotScanCachePath = func() string { return filepath.Join(dir, "copilot-scan-cache.json") }
	qwenScanCachePath = func() string { return filepath.Join(dir, "qwen-scan-cache.json") }
	cursorPlanCachePath = func() string { return filepath.Join(dir, "cursor-plan-cache.json") }
	cursorWorkspaceScanCachePath = func() string { return filepath.Join(dir, "cursor-workspace-cache.json") }
	return dir
}

func TestUsageScanCacheRejectsOldSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	envelope, err := json.Marshal(map[string]any{
		"schemaVersion": usageScanCacheSchemaVersion + 1,
		"data":          json.RawMessage(`{"value":"stale"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, envelope, 0o600); err != nil {
		t.Fatal(err)
	}
	var dst struct {
		Value string `json:"value"`
	}
	if readUsageScanCache(path, &dst) {
		t.Fatal("cache with a different schemaVersion must be ignored")
	}
}

func TestScanCodexLatestLogResumesAppendsAndHandlesTruncation(t *testing.T) {
	isolateUsageScanCaches(t)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("CODEX_HOME", filepath.Join(tmp, ".codex"))
	t.Setenv("OCT_CODEX_USAGE_ENDPOINT", "")

	logDir := filepath.Join(tmp, ".codex", "sessions", "2026", "12", "17")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "rollout-2026-12-17.jsonl")
	first := `{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":16.0,"window_minutes":300},"secondary":{"used_percent":72.0,"window_minutes":10080}}}}` + "\n"
	if err := os.WriteFile(logPath, []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}

	result := FetchCodexUsage(t.Context())
	if result.Buckets["5h"] != "16.0" || result.Buckets["7d"] != "72.0" {
		t.Fatalf("first scan buckets = %#v, want 5h=16.0 7d=72.0", result.Buckets)
	}
	var cache codexScanCacheEntry
	if !readUsageScanCache(codexScanCachePath(), &cache) {
		t.Fatal("expected a persisted codex scan cache")
	}
	if cache.Offset != int64(len(first)) {
		t.Fatalf("cached offset = %d, want %d", cache.Offset, len(first))
	}

	// A partial appended line must not be consumed or parsed yet.
	second := `{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":20.0,"window_minutes":300},"secondary":{"used_percent":81.0,"window_minutes":10080}}}}` + "\n"
	half := len(second) / 2
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(second[:half]); err != nil {
		t.Fatal(err)
	}
	f.Close()

	result = FetchCodexUsage(t.Context())
	if result.Buckets["5h"] != "16.0" || result.Buckets["7d"] != "72.0" {
		t.Fatalf("partial append changed buckets early: %#v", result.Buckets)
	}

	f, err = os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(second[half:]); err != nil {
		t.Fatal(err)
	}
	f.Close()

	result = FetchCodexUsage(t.Context())
	if result.Buckets["5h"] != "20.0" || result.Buckets["7d"] != "81.0" {
		t.Fatalf("appended scan buckets = %#v, want 5h=20.0 7d=81.0", result.Buckets)
	}

	// Truncating the log to a shorter replacement must reset the offset and
	// recompute from the new contents.
	rotation := `{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":5.0,"window_minutes":300},"secondary":{"used_percent":30.0,"window_minutes":10080}}}}` + "\n"
	if err := os.WriteFile(logPath, []byte(rotation), 0o644); err != nil {
		t.Fatal(err)
	}
	result = FetchCodexUsage(t.Context())
	if result.Buckets["5h"] != "5.0" || result.Buckets["7d"] != "30.0" {
		t.Fatalf("rotated scan buckets = %#v, want 5h=5.0 7d=30.0", result.Buckets)
	}
}

func TestScanCopilotSessionLogsCachesAndCountsAppends(t *testing.T) {
	isolateUsageScanCaches(t)
	sessionDir := t.TempDir()
	sessionA := filepath.Join(sessionDir, "session-a")
	if err := os.MkdirAll(sessionA, 0o755); err != nil {
		t.Fatal(err)
	}
	eventsA := filepath.Join(sessionA, "events.jsonl")
	initial := strings.Join([]string{
		`{"type":"user.message","data":{"content":"hi"}}`,
		`{"type":"assistant.message","data":{"outputTokens":10}}`,
		`{"type":"assistant.message","data":{"outputTokens":5}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(eventsA, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	msgs, tokens, found, err := scanCopilotSessionLogs(context.Background(), sessionDir)
	if err != nil || !found || msgs != 2 || tokens != 15 {
		t.Fatalf("initial scan = %d msgs, %d tokens, found=%v; want 2/15/true", msgs, tokens, found)
	}

	f, err := os.OpenFile(eventsA, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, `{"type":"assistant.message","data":{"outputTokens":7}}`)
	f.Close()

	msgs, tokens, found, err = scanCopilotSessionLogs(context.Background(), sessionDir)
	if err != nil || !found || msgs != 3 || tokens != 22 {
		t.Fatalf("after append = %d msgs, %d tokens, found=%v; want 3/22/true", msgs, tokens, found)
	}

	sessionB := filepath.Join(sessionDir, "session-b")
	if err := os.MkdirAll(sessionB, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionB, "events.jsonl"), []byte(`{"type":"assistant.message","data":{"outputTokens":3}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	msgs, tokens, _, _ = scanCopilotSessionLogs(context.Background(), sessionDir)
	if msgs != 4 || tokens != 25 {
		t.Fatalf("with second session = %d msgs, %d tokens; want 4/25", msgs, tokens)
	}

	// Replacing eventsA with shorter content must invalidate its cached
	// totals instead of carrying the old messages forward.
	if err := os.WriteFile(eventsA, []byte(`{"type":"assistant.message","data":{"outputTokens":1}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	msgs, tokens, _, _ = scanCopilotSessionLogs(context.Background(), sessionDir)
	if msgs != 2 || tokens != 4 {
		t.Fatalf("after truncation = %d msgs, %d tokens; want 2/4", msgs, tokens)
	}
}

func TestCopilotGhAuthTokenCachesWithinTTL(t *testing.T) {
	resetCopilotGhTokenCache()
	t.Cleanup(resetCopilotGhTokenCache)

	origCommand := copilotGhTokenCommand
	origNow := copilotGhTokenNow
	t.Cleanup(func() {
		copilotGhTokenCommand = origCommand
		copilotGhTokenNow = origNow
	})

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	copilotGhTokenNow = func() time.Time { return now }
	calls := 0
	copilotGhTokenCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		calls++
		return "gho_test_token\n", nil
	}

	token, err := copilotGhAuthToken(t.Context())
	if err != nil || token != "gho_test_token" {
		t.Fatalf("first token = %q, err = %v", token, err)
	}
	token, err = copilotGhAuthToken(t.Context())
	if err != nil || token != "gho_test_token" {
		t.Fatalf("cached token = %q, err = %v", token, err)
	}
	if calls != 1 {
		t.Fatalf("gh auth token called %d times within TTL, want 1", calls)
	}

	now = now.Add(copilotGhTokenTTL + time.Second)
	if _, err := copilotGhAuthToken(t.Context()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("gh auth token called %d times after TTL, want 2", calls)
	}
}

func TestCollectQwenUsageCachesAppendsAndResetsTruncation(t *testing.T) {
	isolateUsageScanCaches(t)
	qwenHome := t.TempDir()
	dir := filepath.Join(qwenHome, "usage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	today := now.Format("2006-01-02")
	file := filepath.Join(dir, "token-usage-2026-12.jsonl")
	initial := strings.Join([]string{
		`{"date":"` + today + `","authType":"qwen-oauth"}`,
		`{"date":"` + today + `","authType":"qwen-oauth"}`,
		`{"date":"` + now.AddDate(0, 0, -1).Format("2006-01-02") + `","authType":"qwen-oauth"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(file, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	count, plan, any := collectQwenUsage(qwenHome, now)
	if count != 2 || plan != "OAuth" || !any {
		t.Fatalf("initial = count %d plan %q any %v; want 2/OAuth/true", count, plan, any)
	}

	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, `{"date":"`+today+`","authType":"qwen-oauth"}`)
	f.Close()

	count, plan, any = collectQwenUsage(qwenHome, now)
	if count != 3 || plan != "OAuth" || !any {
		t.Fatalf("after append = count %d plan %q any %v; want 3/OAuth/true", count, plan, any)
	}

	// Rewriting with fewer records must drop the cached count for the file.
	if err := os.WriteFile(file, []byte(`{"date":"`+today+`","authType":"qwen-oauth"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	count, plan, any = collectQwenUsage(qwenHome, now)
	if count != 1 || plan != "OAuth" || !any {
		t.Fatalf("after truncation = count %d plan %q any %v; want 1/OAuth/true", count, plan, any)
	}
}

func TestScanCodexLatestLogPersistsResetForEmptiedLog(t *testing.T) {
	isolateUsageScanCaches(t)
	logPath := filepath.Join(t.TempDir(), "rollout.jsonl")
	line := func(primary, weekly string) string {
		return `{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":` + primary + `,"window_minutes":300},"secondary":{"used_percent":` + weekly + `,"window_minutes":10080}}}}` + "\n"
	}
	original := line("16.0", "72.0")
	if err := os.WriteFile(logPath, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	scan := func(wantWeekly, wantPrimary string) {
		t.Helper()
		limits, err := scanCodexLatestLog(context.Background(), logPath)
		weekly, primary := limits.current(time.Now())
		if err != nil || weekly != wantWeekly || primary != wantPrimary {
			t.Fatalf("scan = 7d %q 5h %q err %v; want %q/%q", weekly, primary, err, wantWeekly, wantPrimary)
		}
	}
	scan("72.0", "16.0")

	if err := os.Truncate(logPath, 0); err != nil {
		t.Fatal(err)
	}
	scan("", "")

	// Only the first line carries values; resuming at the old offset would
	// read nothing but filler and keep the stale ones.
	regrown := line("5.0", "30.0") + strings.Repeat(`{"type":"event_msg","payload":{"type":"agent_message"}}`+"\n", 10)
	if len(regrown) < len(original) {
		t.Fatalf("regrown log is shorter than the original: %d < %d", len(regrown), len(original))
	}
	if err := os.WriteFile(logPath, []byte(regrown), 0o644); err != nil {
		t.Fatal(err)
	}
	scan("30.0", "5.0")
}

func TestScanCodexLatestLogUnchangedDoesNotRewriteCache(t *testing.T) {
	isolateUsageScanCaches(t)
	logPath := filepath.Join(t.TempDir(), "rollout.jsonl")
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	assertNoRewrite := func() {
		t.Helper()
		if _, err := scanCodexLatestLog(context.Background(), logPath); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(codexScanCachePath(), old, old); err != nil {
			t.Fatal(err)
		}
		if _, err := scanCodexLatestLog(context.Background(), logPath); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(codexScanCachePath())
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(old) {
			t.Fatalf("unchanged log rewrote the cache at %v", info.ModTime())
		}
	}

	if err := os.WriteFile(logPath, []byte(`{"type":"event_msg"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertNoRewrite()

	// Emptied log: the reset is persisted once, then stays write-free.
	if err := os.Truncate(logPath, 0); err != nil {
		t.Fatal(err)
	}
	assertNoRewrite()
}

func TestScanCopilotSessionLogsPersistsResetForEmptiedLog(t *testing.T) {
	isolateUsageScanCaches(t)
	sessionDir := t.TempDir()
	events := filepath.Join(sessionDir, "session-a", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(events), 0o755); err != nil {
		t.Fatal(err)
	}
	original := strings.Repeat(`{"type":"assistant.message","data":{"outputTokens":10}}`+"\n", 2)
	if err := os.WriteFile(events, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	scan := func(wantMsgs, wantTokens int) {
		t.Helper()
		msgs, tokens, _, err := scanCopilotSessionLogs(context.Background(), sessionDir)
		if err != nil || msgs != wantMsgs || tokens != wantTokens {
			t.Fatalf("scan = %d msgs, %d tokens, err %v; want %d/%d", msgs, tokens, err, wantMsgs, wantTokens)
		}
	}
	scan(2, 20)

	if err := os.Truncate(events, 0); err != nil {
		t.Fatal(err)
	}
	scan(0, 0)

	regrown := `{"type":"assistant.message","data":{"outputTokens":7}}` + "\n" +
		strings.Repeat(`{"type":"user.message","data":{"content":"hi"}}`+"\n", 5)
	if len(regrown) < len(original) {
		t.Fatalf("regrown log is shorter than the original: %d < %d", len(regrown), len(original))
	}
	if err := os.WriteFile(events, []byte(regrown), 0o644); err != nil {
		t.Fatal(err)
	}
	scan(1, 7)
}

func TestCollectQwenUsagePersistsResetForEmptiedLog(t *testing.T) {
	isolateUsageScanCaches(t)
	qwenHome := t.TempDir()
	file := filepath.Join(qwenHome, "usage", "token-usage-2026-12.jsonl")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.Local)
	today := now.Format("2006-01-02")
	original := strings.Repeat(`{"date":"`+today+`","authType":"qwen-oauth"}`+"\n", 2)
	if err := os.WriteFile(file, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	scan := func(wantCount int, wantPlan string) {
		t.Helper()
		count, plan, _ := collectQwenUsage(qwenHome, now)
		if count != wantCount || plan != wantPlan {
			t.Fatalf("scan = count %d plan %q; want %d/%q", count, plan, wantCount, wantPlan)
		}
	}
	scan(2, "OAuth")

	if err := os.Truncate(file, 0); err != nil {
		t.Fatal(err)
	}
	scan(0, "")

	regrown := `{"date":"` + today + `","authType":"api-key"}` + "\n" +
		strings.Repeat("filler\n", 20)
	if len(regrown) < len(original) {
		t.Fatalf("regrown log is shorter than the original: %d < %d", len(regrown), len(original))
	}
	if err := os.WriteFile(file, []byte(regrown), 0o644); err != nil {
		t.Fatal(err)
	}
	scan(1, "API Key")
}

func TestDetectCursorPlanCachesUntilAuthChangesOrTTLExpires(t *testing.T) {
	isolateUsageScanCaches(t)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	origCommand := usageCommandOutput
	t.Cleanup(func() { usageCommandOutput = origCommand })
	calls := 0
	usageCommandOutput = func(parent context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		calls++
		return "Subscription Tier   Pro\n", nil
	}

	plan, source := detectCursorPlan(t.Context())
	if plan != "pro" || source != "cursor-agent about" {
		t.Fatalf("plan = %q source = %q", plan, source)
	}
	plan, _ = detectCursorPlan(t.Context())
	if plan != "pro" || calls != 1 {
		t.Fatalf("cached plan = %q calls = %d, want pro/1", plan, calls)
	}

	// A new auth token changes the digest and forces a fresh probe.
	authDir := filepath.Join(tmp, ".config", "cursor")
	if runtime.GOOS == "windows" {
		appData := filepath.Join(tmp, "AppData", "Roaming")
		t.Setenv("APPDATA", appData)
		authDir = filepath.Join(appData, "cursor")
	}
	if err := os.MkdirAll(authDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(authDir, "auth.json"), []byte(`{"accessToken":"token-a"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, _ = detectCursorPlan(t.Context())
	if plan != "pro" || calls != 2 {
		t.Fatalf("after auth change plan = %q calls = %d, want pro/2", plan, calls)
	}

	// An expired cache entry also forces a fresh probe.
	writeUsageScanCache(cursorPlanCachePath(), cursorPlanCacheEntry{
		CheckedAtMs: time.Now().Add(-cursorPlanCacheTTL - time.Minute).UnixMilli(),
		Plan:        "pro",
		Source:      "cursor-agent about",
		AuthDigest:  cursorPlanAuthDigest("token-a"),
	})
	_, _ = detectCursorPlan(t.Context())
	if calls != 3 {
		t.Fatalf("after TTL expiry calls = %d, want 3", calls)
	}
}

func TestCountCursorWorkspaceStorageUsesCachedRootStamp(t *testing.T) {
	isolateUsageScanCaches(t)
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	}

	var root string
	switch runtime.GOOS {
	case "darwin":
		root = filepath.Join(tmp, "Library", "Application Support", "Cursor", "User", "workspaceStorage")
	case "windows":
		root = filepath.Join(tmp, "AppData", "Roaming", "Cursor", "User", "workspaceStorage")
	default:
		root = filepath.Join(tmp, ".config", "Cursor", "User", "workspaceStorage")
	}
	if err := os.MkdirAll(filepath.Join(root, "session-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "session-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	count, paths := countCursorWorkspaceStorage()
	if count != 2 || len(paths) != 1 {
		t.Fatalf("initial count = %d paths = %v, want 2/[root]", count, paths)
	}
	var cache cursorWorkspaceScanCache
	if !readUsageScanCache(cursorWorkspaceScanCachePath(), &cache) {
		t.Fatal("expected a persisted workspace scan cache")
	}

	if err := os.MkdirAll(filepath.Join(root, "session-3"), 0o755); err != nil {
		t.Fatal(err)
	}
	count, _ = countCursorWorkspaceStorage()
	if count != 3 {
		t.Fatalf("after adding session count = %d, want 3", count)
	}

	if err := os.RemoveAll(filepath.Join(root, "session-1")); err != nil {
		t.Fatal(err)
	}
	count, _ = countCursorWorkspaceStorage()
	if count != 2 {
		t.Fatalf("after removing session count = %d, want 2", count)
	}
}

func TestClaudeKeychainProbeCachesAndInvalidates(t *testing.T) {
	invalidateClaudeKeychainCache()
	t.Cleanup(invalidateClaudeKeychainCache)

	origCommand := execCommand
	origNow := claudeKeychainNow
	t.Cleanup(func() {
		execCommand = origCommand
		claudeKeychainNow = origNow
	})

	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	claudeKeychainNow = func() time.Time { return now }
	calls := 0
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if name != "security" {
			return exec.Command(name, args...)
		}
		calls++
		// Reuse the TestSecurityHelper subprocess from claude_test.go so the
		// fake command returns through a real os/exec pipe.
		cs := []string{"-test.run=TestSecurityHelper", "--"}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = []string{"GO_WANT_SECURITY_OUTPUT=" + `{"claudeAiOauth":{"accessToken":"token","expiresAt":4102444800000}}`}
		return cmd
	}

	home := t.TempDir()
	credsFile := filepath.Join(home, ".claude", ".credentials.json")
	if _, found := readClaudeKeychainCredentials(t.Context(), credsFile); !found {
		t.Fatal("expected keychain probe to find mock credentials")
	}
	if _, found := readClaudeKeychainCredentials(t.Context(), credsFile); !found {
		t.Fatal("expected cached keychain probe to still succeed")
	}
	if calls != 1 {
		t.Fatalf("security probe called %d times within TTL, want 1", calls)
	}

	// A credentials-file change invalidates the cache immediately.
	if err := os.MkdirAll(filepath.Dir(credsFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credsFile, []byte(`{"access_token":"changed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _ = readClaudeKeychainCredentials(t.Context(), credsFile)
	if calls != 2 {
		t.Fatalf("security probe called %d times after credential file change, want 2", calls)
	}

	// The 401 invalidation path and TTL expiry both force a new probe.
	invalidateClaudeKeychainCache()
	_, _ = readClaudeKeychainCredentials(t.Context(), credsFile)
	if calls != 3 {
		t.Fatalf("security probe called %d times after invalidation, want 3", calls)
	}
	now = now.Add(claudeKeychainCacheTTL + time.Second)
	_, _ = readClaudeKeychainCredentials(t.Context(), credsFile)
	if calls != 4 {
		t.Fatalf("security probe called %d times after TTL, want 4", calls)
	}
}

func TestCodexScanStopsWhenCanceled(t *testing.T) {
	isolateUsageScanCaches(t)
	logPath := filepath.Join(t.TempDir(), "rollout.jsonl")
	line := `{"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":16,"window_minutes":300}}}}` + "\n"
	if err := os.WriteFile(logPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := scanCodexLatestLog(ctx, logPath); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	limits, err := scanCodexLatestLog(context.Background(), logPath)
	if _, primary := limits.current(time.Now()); err != nil || primary != "16.0" {
		t.Fatalf("scan after cancel = %q, %v", primary, err)
	}
}
