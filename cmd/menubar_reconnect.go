package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/execenv"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

var menubarReconnectCmd = &cobra.Command{
	Use:          "reconnect <provider>",
	Hidden:       true,
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if runtime.GOOS != "darwin" {
			return fmt.Errorf("opening Terminal for reconnection requires macOS")
		}
		command, err := menubarReconnectCommand(args[0])
		if err != nil {
			return err
		}
		return openReconnectTerminal(cmd.Context(), command)
	},
}

// Resolve the same command for the badge and the click. No login process
// is started during refresh, and a tool removed between the two is rechecked.
func markReconnectAvailability(results []usage.UsageResult) {
	for i := range results {
		if runtime.GOOS == "darwin" && results[i].AuthRequired {
			_, err := menubarReconnectCommand(results[i].Provider)
			results[i].CanReconnect = err == nil
		}
	}
}

func menubarReconnectCommand(label string) (string, error) {
	provider, alias, named := strings.Cut(label, ":")
	if named && (alias == "" || !usage.ProviderSupportsAccounts(provider)) {
		return "", fmt.Errorf("unsupported account %q", label)
	}

	var bin, homeKey, defaultDir, instruction string
	args := []string{"login"}
	switch provider {
	case "antigravity":
		bin = "agy"
	case "claude", "claude-code":
		bin, args = "claude", []string{"auth", "login"}
	case "codex":
		bin, homeKey, defaultDir = "codex", "CODEX_HOME", ".codex"
	case "kimi":
		bin, homeKey, defaultDir = "kimi", "KIMI_CODE_HOME", ".kimi-code"
	case "grok":
		bin, homeKey, defaultDir = "grok", "GROK_HOME", ".grok"
	case "copilot":
		bin, args = "gh", []string{"auth", "login", "--hostname", "github.com"}
	case "cursor":
		bin = "cursor-agent"
	case "commandcode":
		bin = "commandcode"
	case "opencode", "zai":
		// The provider selector works with both generations of OpenCode.
		bin, args = "opencode", []string{"auth", "login"}
		instruction = "Choose OpenCode Go to reconnect."
		if provider == "zai" {
			instruction = "Choose your Z.ai or Zhipu integration to reconnect."
		}
	default:
		return "", fmt.Errorf("interactive login is unavailable for %q", label)
	}
	path, err := execenv.LookPath(bin)
	if err != nil || !filepath.IsAbs(path) {
		return "", fmt.Errorf("cannot find %s for %s login", bin, label)
	}

	if provider == "antigravity" {
		octPath, err := os.Executable()
		if err != nil {
			return "", fmt.Errorf("locate oct for Antigravity reconnection: %w", err)
		}
		// Keep the lock, cache and non-destructive session handling in oct.
		return "PATH=" + shellQuote(filepath.Dir(path)) + ":$PATH " +
			buildMenubarExecCommand(octPath, "usage", "reconnect", provider), nil
	}
	if homeKey != "" {
		home, err := reconnectHome(provider, alias, homeKey, defaultDir)
		if err != nil {
			return "", err
		}
		return buildMenubarExecCommand("/bin/mkdir", "-p", "-m", "700", "--", home) + " && " +
			buildMenubarExecCommand("/usr/bin/env", homeKey+"="+home, path, "login"), nil
	}
	command := buildMenubarExecCommand(path, args...)
	if instruction != "" {
		command = buildMenubarExecCommand("/bin/echo", instruction) + "\n" + command
	}
	return command, nil
}

// A sole account is displayed without its alias. Never silently switch a
// stale or ambiguous row to the default account in Terminal's new shell.
func reconnectHome(provider, alias, homeKey, defaultDir string) (string, error) {
	accounts := usage.AccountsForProvider(provider)
	if alias != "" {
		for _, account := range accounts {
			if account.Name == alias {
				return account.Home, nil
			}
		}
		return "", fmt.Errorf("no %s account named %q", provider, alias)
	}
	switch len(accounts) {
	case 0:
		if home := strings.TrimSpace(os.Getenv(homeKey)); home != "" {
			return filepath.Abs(home)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve %s home: %w", provider, err)
		}
		return filepath.Join(home, defaultDir), nil
	case 1:
		return accounts[0].Home, nil
	default:
		return "", fmt.Errorf("select a named %s account", provider)
	}
}

// Open a .command document so Terminal runs the login without Apple Events
// automation permission. Terminal opens it asynchronously; the script owns
// cleanup once its shell has opened the file.
func openReconnectTerminal(parent context.Context, command string) error {
	script, err := writeReconnectScript(command)
	if err != nil {
		return fmt.Errorf("prepare Terminal login: %w", err)
	}

	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/open", "-b", "com.apple.Terminal", script).CombinedOutput()
	if err != nil {
		_ = os.Remove(script)
		if ctx.Err() != nil {
			return fmt.Errorf("open Terminal: %w", ctx.Err())
		}
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("open Terminal: %s", detail)
		}
		return fmt.Errorf("open Terminal: %w", err)
	}
	return nil
}

func writeReconnectScript(command string) (string, error) {
	file, err := os.CreateTemp("", "oct-reconnect-*.command")
	if err != nil {
		return "", err
	}
	if _, err = file.WriteString("#!/bin/sh\n/bin/rm -f -- \"$0\"\n" + command + "\n"); err == nil {
		err = file.Chmod(0o700)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func runInTerminal(parent context.Context, command string) error {
	// A macOS automation prompt can block until the user answers.
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", buildTerminalAppleScript(command)).CombinedOutput()
	if ctx.Err() != nil {
		return fmt.Errorf("open Terminal: %w", ctx.Err())
	}
	if err != nil {
		if detail := strings.TrimSpace(string(output)); detail != "" {
			return fmt.Errorf("open Terminal: %s", detail)
		}
		return fmt.Errorf("open Terminal: %w", err)
	}
	return nil
}
