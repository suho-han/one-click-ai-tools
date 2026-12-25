package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestConfigSetToolsNoneAndAll(t *testing.T) {
	path := alertConfigFile(t, "enabled_tools: []\n")
	alertRun(t, path, "config", "list")
	if len(usage.SelectedTools()) == 0 {
		t.Fatal("an empty list from an older version must still mean every tool")
	}
	// Any later write keeps that meaning.
	alertRun(t, path, "alert", "config", "set", "enabled", "false")
	alertRun(t, path, "config", "list")
	if len(usage.SelectedTools()) == 0 {
		t.Fatal("an unrelated write turned every tool off")
	}
	alertRun(t, path, "config", "set", "tools", "none")
	alertRun(t, path, "config", "list")
	if got := usage.SelectedTools(); len(got) != 0 {
		t.Fatalf("none selected %d tools", len(got))
	}
	alertRun(t, path, "config", "set", "tools", "all")
	alertRun(t, path, "config", "list")
	if len(usage.SelectedTools()) == 0 {
		t.Fatal("all selected nothing")
	}
}

func TestDoctorRunsWithUnreadableConfig(t *testing.T) {
	path := alertConfigFile(t, "enabled_tools: [\n")
	viperResetForTest(t)
	t.Cleanup(func() { configLoadErr = nil })
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"--config", path, "doctor", "credentials", "--json=false"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "failed to load config") || !strings.Contains(stdout.String(), "credentials doctor") {
		t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestDoNotTrackValues(t *testing.T) {
	for value, want := range map[string]bool{"": false, "0": false, "false": false, "1": true, "true": true, "yes": true} {
		t.Setenv("DO_NOT_TRACK", value)
		if got := doNotTrack(); got != want {
			t.Errorf("DO_NOT_TRACK=%q: got %v, want %v", value, got, want)
		}
	}
}

func TestAnalyticsNoticeRunIsReportedOnce(t *testing.T) {
	home := t.TempDir()
	command := *versionCmd
	command.SetErr(&bytes.Buffer{})
	if !showAnalyticsNotice(&command, home) {
		t.Fatal("first run did not show the notice")
	}
	if showAnalyticsNotice(&command, home) {
		t.Fatal("second run showed the notice again")
	}
}

func TestAllProvidersFailed(t *testing.T) {
	bad, good := usage.UsageResult{Status: "error"}, usage.UsageResult{Status: "warn"}
	if !allProvidersFailed([]usage.UsageResult{bad, bad}) || allProvidersFailed([]usage.UsageResult{bad, good}) || allProvidersFailed(nil) {
		t.Fatal("unexpected result")
	}
}

func TestNonInteractiveUpdateReportsNothingInstalled(t *testing.T) {
	command := *updateCmd
	command.SetIn(strings.NewReader(""))
	command.SetOut(&bytes.Buffer{})
	if _, err := confirmSelfUpdate(&command, "0.1.0", "0.2.0"); err == nil {
		t.Fatal("self update returned no error")
	}
	if _, err := confirmBrewUpgrade(&command); err == nil {
		t.Fatal("brew upgrade returned no error")
	}
}

func TestRemovingAccountClearsLegacyEntry(t *testing.T) {
	home := filepath.Join(t.TempDir(), "legacy")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	path := alertConfigFile(t, "codex_accounts:\n  - name: legacy\n    home: "+filepath.ToSlash(home)+"\n")
	alertRun(t, path, "config", "account", "remove", "codex", "legacy")
	alertRun(t, path, "config", "list")
	if got := usage.AccountConfigEntries(); len(got) != 0 {
		t.Fatalf("accounts = %v (codex_accounts = %v)", got, viper.Get("codex_accounts"))
	}
}

func TestConfigWriteDoesNotSaveEnvironmentValues(t *testing.T) {
	path := alertConfigFile(t, "menubar_title_mode: compact\nusage_alert_thresholds:\n  7d: 71\n")
	t.Setenv("OCT_USAGE_ALERT_THRESHOLDS_7D", "99")
	t.Setenv("OCT_TELEMETRY_ENABLED", "false")
	t.Setenv("OCT_MENUBAR_TITLE_MODE", "oct")
	alertRun(t, path, "alert", "config", "set", "cooldown_minutes", "30")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "telemetry_enabled") || !strings.Contains(got, "menubar_title_mode: compact") || !strings.Contains(got, "7d: 71") || !strings.Contains(got, "usage_alert_cooldown_minutes: 30") {
		t.Fatalf("saved config:\n%s", got)
	}
}

func TestConfigWriteSavesExplicitValueMatchingEnvironment(t *testing.T) {
	path := alertConfigFile(t, "telemetry_enabled: true\n")
	t.Setenv("OCT_TELEMETRY_ENABLED", "false")
	alertRun(t, path, "config", "set", "telemetry-enabled", "false")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "telemetry_enabled: false") {
		t.Fatalf("saved config:\n%s", data)
	}
}

func TestConfigMigrationIgnoresEnvironmentTools(t *testing.T) {
	path := alertConfigFile(t, "enabled_tools: []\n")
	t.Setenv("OCT_ENABLED_TOOLS", "claude")
	alertRun(t, path, "alert", "config", "set", "cooldown_minutes", "30")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// All tools are stored as no entry, which older versions also understand.
	if got := string(data); strings.Contains(got, "claude") || strings.Contains(got, "enabled_tools") || !strings.Contains(got, "config_version: 2") {
		t.Fatalf("saved config:\n%s", got)
	}
}

func TestAlertMigrationIgnoresEnvironmentThreshold(t *testing.T) {
	path := alertConfigFile(t, "usage_alert_threshold_percent: 90\nusage_alert_thresholds:\n  default: 80\n")
	t.Setenv("OCT_USAGE_ALERT_THRESHOLD_PERCENT", "95")
	alertRun(t, path, "alert", "config", "set", "cooldown_minutes", "30")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); strings.Contains(got, "95") || !strings.Contains(got, "default: 90") {
		t.Fatalf("saved config:\n%s", got)
	}
}
