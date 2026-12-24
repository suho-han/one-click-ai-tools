package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestMenubarReconnectCommandRunsLoginForDisplayedAccount(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Terminal login command is written for a Unix shell")
	}
	dir := t.TempDir()
	for _, bin := range []string{"codex", "claude"} {
		if err := os.WriteFile(filepath.Join(dir, bin), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" \"$CODEX_HOME\"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	defaultHome := filepath.Join(dir, "default")
	t.Setenv("CODEX_HOME", defaultHome)
	workHome := filepath.Join(dir, "work's profile")
	personalHome := filepath.Join(dir, "personal")
	t.Cleanup(func() { viper.Set("accounts", nil) })
	work := map[string]string{"name": "work", "home": workHome}
	personal := map[string]string{"name": "personal", "home": personalHome}

	for _, tc := range []struct {
		name, provider, want string
		accounts             []map[string]string
	}{
		{name: "default", provider: "codex", want: "login\n" + defaultHome},
		{name: "sole account", provider: "codex", want: "login\n" + workHome, accounts: []map[string]string{work}},
		{name: "named account", provider: "codex:personal", want: "login\n" + personalHome, accounts: []map[string]string{work, personal}},
		{name: "Claude", provider: "claude-code", want: "auth login\n" + defaultHome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Set("accounts", map[string][]map[string]string{"codex": tc.accounts})
			command, err := menubarReconnectCommand(tc.provider)
			if err != nil {
				t.Fatal(err)
			}
			script, err := writeReconnectScript(command)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(script) })
			output, err := exec.Command(script).CombinedOutput()
			if got := strings.TrimSpace(string(output)); err != nil || got != tc.want {
				t.Fatalf("login received %q, want %q (error: %v)", got, tc.want, err)
			}
			if _, err := os.Stat(script); !os.IsNotExist(err) {
				t.Fatalf("Terminal login script was not removed after opening: %v", err)
			}
		})
	}
	if _, err := menubarReconnectCommand("codex:missing"); err == nil {
		t.Fatal("expected unknown account to be rejected, not logged in to the default home")
	}
}

func TestMenubarReconnectProviderLogins(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Terminal login command is written for a Unix shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("GROK_HOME", filepath.Join(dir, "default grok"))
	work := filepath.Join(dir, "work's account")
	other := filepath.Join(dir, "other")
	viper.Set("accounts", map[string][]map[string]string{
		"kimi": {{"name": "work", "home": work}, {"name": "other", "home": other}},
		"grok": {{"name": "work", "home": work}},
	})
	t.Cleanup(func() { viper.Set("accounts", nil) })
	for _, bin := range []string{"cursor-agent", "gh", "commandcode", "opencode", "kimi", "grok", "agy"} {
		script := `#!/bin/sh
printf '%s %s' "${0##*/}" "$*"
case "${0##*/}" in
  kimi) printf ' %s' "$KIMI_CODE_HOME" ;;
  grok) printf ' %s' "$GROK_HOME" ;;
esac
`
		if err := os.WriteFile(filepath.Join(dir, bin), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ label, want string }{
		{"cursor", "cursor-agent login"},
		{"commandcode", "commandcode login"},
		{"copilot", "gh auth login --hostname github.com"},
		{"kimi:work", "kimi login " + work},
		{"kimi:other", "kimi login " + other},
		{"grok", "grok login " + work},
		{"opencode", "Choose OpenCode Go to reconnect.\nopencode auth login"},
		{"zai", "Choose your Z.ai or Zhipu integration to reconnect.\nopencode auth login"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			command, err := menubarReconnectCommand(tc.label)
			if err != nil {
				t.Fatal(err)
			}
			script, err := writeReconnectScript(command)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(script) })
			cmd := exec.Command(script)
			cmd.Env = []string{"PATH=/usr/bin:/bin"}
			if got, err := cmd.CombinedOutput(); err != nil || string(got) != tc.want {
				t.Fatalf("login = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
	if command, err := menubarReconnectCommand("antigravity"); err != nil || !strings.Contains(command, "'usage' 'reconnect' 'antigravity'") || strings.Contains(command, "logout") {
		t.Fatalf("unexpected Antigravity reconnect: %s, %v", command, err)
	}
	for _, label := range []string{"kimi", "kimi:missing", "kimi:", "grok:work;true", "cursor:work", "claude:work", "unknown", "openrouter", "qwen", "deepseek", "minimax"} {
		if _, err := menubarReconnectCommand(label); err == nil {
			t.Errorf("unexpected login for %s", label)
		}
	}
}

func TestMenubarReconnectAvailability(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS menubar only")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	// The availability check must never actually execute the login CLI.
	marker := filepath.Join(dir, "invoked")
	bin := filepath.Join(dir, "cursor-agent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n: > "+shellQuote(marker)+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	rows := []usage.UsageResult{
		{Provider: "cursor", Status: "warn", AuthRequired: true},
		{Provider: "cursor", Status: "warn"},
		{Provider: "unknown", Status: "warn", AuthRequired: true},
	}
	markReconnectAvailability(rows)
	if !rows[0].CanReconnect || rows[1].CanReconnect || rows[2].CanReconnect {
		t.Fatalf("availability: %+v", rows)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("availability executed login command")
	}
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	// A relative PATH entry is not a reliable command in a fresh Terminal.
	t.Setenv("PATH", "relative")
	t.Chdir(dir)
	if err := os.Mkdir("relative", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("relative/cursor-agent", []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	markReconnectAvailability(rows)
	if rows[0].CanReconnect {
		t.Fatal("unavailable login must hide the action")
	}
}
