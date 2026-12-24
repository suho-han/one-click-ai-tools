package update

import (
	"bytes"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func symlinkOrSkip(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		if runtime.GOOS == "windows" && (errors.Is(err, syscall.Errno(1314)) || strings.Contains(strings.ToLower(err.Error()), "privilege")) {
			t.Skipf("symlink requires Developer Mode or admin: %v", err)
		}
		t.Fatalf("Symlink() error = %v", err)
	}
}

func commandBase(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, ".exe")
}

func TestDetectManagerCursorAgent(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	manager := DetectManager(t.Context(), Tool{
		Name:          "Cursor",
		Package:       "cursor-agent",
		BinaryName:    "cursor-agent",
		BinaryAliases: []string{"cursor", "agent"},
	})

	if manager != CursorAgent {
		t.Fatalf("DetectManager(cursor-agent) = %q, want %q", manager, CursorAgent)
	}
}

func TestDetectManagerClaudeNative(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	versionDir := filepath.Join(home, ".local", "share", "claude", "versions")
	target := filepath.Join(versionDir, "2.1.214")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(binDir) error = %v", err)
	}
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(versionDir) error = %v", err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	linkPath := filepath.Join(binDir, "claude")
	symlinkOrSkip(t, target, linkPath)

	binaryLookup = func(name string) (string, error) {
		if name == "claude" {
			return linkPath, nil
		}
		return "", errExecutableNotFound
	}

	manager := DetectManager(t.Context(), Tool{
		Name:       "Claude Code",
		Package:    "@anthropic-ai/claude-code",
		BinaryName: "claude",
	})

	if manager != ClaudeNative {
		t.Fatalf("DetectManager(claude native) = %q, want %q", manager, ClaudeNative)
	}
}

func TestDetectManagerAntigravityInstaller(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	manager := DetectManager(t.Context(), Tool{
		Name:          "Antigravity CLI",
		Package:       "github.com/google-antigravity/antigravity-cli",
		BinaryName:    "agy",
		BinaryAliases: []string{"antigravity", "gemini", "gemini-cli"},
	})

	if manager != AntigravityInstaller {
		t.Fatalf("DetectManager(agy missing) = %q, want %q", manager, AntigravityInstaller)
	}
}

func TestDetectManagerAntigravityUpdater(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "agy" {
			return "/Users/test/.local/bin/agy", nil
		}
		return "", errExecutableNotFound
	}

	manager := DetectManager(t.Context(), Tool{
		Name:          "Antigravity CLI",
		Package:       "github.com/google-antigravity/antigravity-cli",
		BinaryName:    "agy",
		BinaryAliases: []string{"antigravity", "gemini", "gemini-cli"},
	})

	if manager != AntigravityUpdater {
		t.Fatalf("DetectManager(agy installed) = %q, want %q", manager, AntigravityUpdater)
	}
}

func TestDetectManagerOpenCodeNative(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "opencode" {
			return "/Users/test/.opencode/bin/opencode", nil
		}
		return "", errExecutableNotFound
	}

	manager := DetectManager(t.Context(), Tool{
		Name:       "OpenCode",
		Package:    "opencode-ai",
		BinaryName: "opencode",
	})

	if manager != OpenCodeNative {
		t.Fatalf("DetectManager(opencode installed) = %q, want %q", manager, OpenCodeNative)
	}
}

func TestDetectManagerCopilotNative(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "copilot" {
			return "/opt/homebrew/bin/copilot", nil
		}
		return "", errExecutableNotFound
	}

	manager := DetectManager(t.Context(), Tool{
		Name:        "GitHub Copilot",
		Package:     "@github/copilot",
		BinaryName:  "copilot",
		BrewPackage: "copilot-cli",
	})

	if manager != CopilotNative {
		t.Fatalf("DetectManager(copilot installed) = %q, want %q", manager, CopilotNative)
	}
}

func TestClaudeNativeInstallCommand(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "claude" {
			return "/Users/test/.local/bin/claude", nil
		}
		return "", errExecutableNotFound
	}

	cmd := ClaudeNative.InstallCommand(Tool{BinaryName: "claude", BinaryAliases: []string{"claude-code"}})
	if len(cmd.Args) != 2 || commandBase(cmd.Args[0]) != "claude" || cmd.Args[1] != "update" {
		t.Fatalf("ClaudeNative.InstallCommand args = %v, want [claude update]", cmd.Args)
	}
}

func TestAntigravityUpdaterInstallCommand(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "agy" {
			return "/Users/test/.local/bin/agy", nil
		}
		return "", errExecutableNotFound
	}

	cmd := AntigravityUpdater.InstallCommand(Tool{BinaryName: "agy", BinaryAliases: []string{"antigravity", "gemini", "gemini-cli"}})
	if len(cmd.Args) != 2 || commandBase(cmd.Args[0]) != "agy" || cmd.Args[1] != "update" {
		t.Fatalf("AntigravityUpdater.InstallCommand args = %v, want [agy update]", cmd.Args)
	}
}

func TestOpenCodeNativeInstallCommand(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "opencode" {
			return "/Users/test/.opencode/bin/opencode", nil
		}
		return "", errExecutableNotFound
	}

	cmd := OpenCodeNative.InstallCommand(Tool{BinaryName: "opencode", BinaryAliases: []string{"opencode-ai"}})
	if len(cmd.Args) != 2 || commandBase(cmd.Args[0]) != "opencode" || cmd.Args[1] != "upgrade" {
		t.Fatalf("OpenCodeNative.InstallCommand args = %v, want [opencode upgrade]", cmd.Args)
	}
}

func TestCopilotNativeInstallCommand(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "copilot" {
			return "/opt/homebrew/bin/copilot", nil
		}
		return "", errExecutableNotFound
	}

	cmd := CopilotNative.InstallCommand(Tool{BinaryName: "copilot"})
	if len(cmd.Args) != 2 || commandBase(cmd.Args[0]) != "copilot" || cmd.Args[1] != "update" {
		t.Fatalf("CopilotNative.InstallCommand args = %v, want [copilot update]", cmd.Args)
	}
}

// hardenedCurl is the prefix every curl that feeds a shell must start with: no
// plain http on the first request or on any redirect, and TLS 1.2 or newer.
const hardenedCurl = "curl --proto '=https' --proto-redir '=https' --tlsv1.2 "

var wantInstallerScripts = map[Manager]string{
	CursorAgent:          hardenedCurl + "-fsS https://cursor.com/install | bash",
	AntigravityInstaller: hardenedCurl + "-fsSL https://antigravity.google/cli/install.sh | bash",
	ClaudeInstaller:      hardenedCurl + "-fsSL https://claude.ai/install.sh | bash",
	CodexInstaller:       hardenedCurl + "-fsSL https://github.com/openai/codex/releases/latest/download/install.sh | bash",
	CopilotInstaller:     hardenedCurl + "-fsSL https://gh.io/copilot-install | bash",
	KimiInstaller:        hardenedCurl + "-fsSL https://code.kimi.com/kimi-code/install.sh | bash",
	QwenInstaller:        hardenedCurl + "-fsSL https://qwen-code-assets.oss-cn-hangzhou.aliyuncs.com/installation/install-qwen-standalone.sh | bash",
	OpenCodeInstaller:    hardenedCurl + "-fsSL https://opencode.ai/install | bash",
}

func TestScriptInstallerCommands(t *testing.T) {
	for manager, script := range wantInstallerScripts {
		cmd := manager.InstallCommand(Tool{})
		want := []string{"-o", "pipefail", "-c", script}
		if base := commandBase(cmd.Args[0]); base != "bash" || !slices.Equal(cmd.Args[1:], want) {
			t.Errorf("%s command = %q %q, want bash %q", manager, base, cmd.Args[1:], want)
		}
	}
}

// declaredManagers reads the Manager constants from the package source, so a
// newly added manager is covered without being listed here by hand.
func declaredManagers(t *testing.T) []Manager {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "manager.go", nil, 0)
	if err != nil {
		t.Fatalf("parse manager.go: %v", err)
	}
	var managers []Manager
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if ident, ok := spec.Type.(*ast.Ident); !ok || ident.Name != "Manager" {
			return true
		}
		for _, value := range spec.Values {
			if lit, ok := value.(*ast.BasicLit); ok {
				name, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote %s: %v", lit.Value, err)
				}
				managers = append(managers, Manager(name))
			}
		}
		return true
	})
	if !slices.Contains(managers, Npm) || !slices.Contains(managers, OpenCodeInstaller) {
		t.Fatalf("manager constants not found in manager.go: %v", managers)
	}
	return managers
}

func TestEveryCurlCommandIsHardenedAndLabeled(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	for _, manager := range declaredManagers(t) {
		cmd := manager.InstallCommand(Tool{Package: "pkg", BinaryName: "tool"})
		line := strings.Join(cmd.Args, " ")
		curls := strings.Count(line, "curl ")
		if hardened := strings.Count(line, hardenedCurl); hardened != curls {
			t.Errorf("%s runs curl without the https-only flags: %q", manager, line)
		}

		var out bytes.Buffer
		printPlans(&out, []Plan{{Tool: Tool{Name: "Fake"}, Manager: manager, InstallCommand: cmd.Args}})
		labeled := strings.Contains(out.String(), "  remote script: downloads and executes\n")
		if labeled != (curls > 0) {
			t.Errorf("%s remote script label = %v, want %v:\n%s", manager, labeled, curls > 0, out.String())
		}
	}
}

func TestCursorAgentNoChangeOutput(t *testing.T) {
	if !CursorAgent.IsNoChangeOutput("Already on the latest version") {
		t.Fatal("expected latest-version message to be treated as no change")
	}
}

const (
	cursorUpdateHelp = "Usage: agent update [options]\n\nUpdate Cursor Agent to the latest version\n\nOptions:\n  -h, --help  Display help for command\n"
	cursorRootHelp   = "Usage: agent [options] [command] [prompt...]\n\nStart the Cursor Agent\n\nCommands:\n  update  Update Cursor Agent to the latest version\n"
)

func cursorTool(t *testing.T) Tool {
	t.Helper()
	for _, tool := range Tools {
		if tool.BinaryName == "cursor-agent" {
			return tool
		}
	}
	t.Fatal("cursor-agent is not a built-in tool")
	return Tool{}
}

// stubCursorProbe makes only the named binaries resolvable and answers every
// probe with output and err; it returns the probe command lines it saw.
func stubCursorProbe(t *testing.T, output string, err error, installed ...string) *[]string {
	t.Helper()
	t.Cleanup(stubManagerDetection(t))
	binaryLookup = func(name string) (string, error) {
		if slices.Contains(installed, name) {
			return "/opt/fake/bin/" + name, nil
		}
		return "", errExecutableNotFound
	}
	calls := &[]string{}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("probe %s %v has no deadline", name, args)
		}
		*calls = append(*calls, strings.Join(append([]string{name}, args...), " "))
		return []byte(output), err
	}
	return calls
}

func TestDetectManagerCursorNative(t *testing.T) {
	calls := stubCursorProbe(t, cursorUpdateHelp, nil, "cursor-agent", "cursor", "agent")

	manager, reason := detectManagerWithReason(t.Context(), cursorTool(t))
	if manager != CursorNative || reason != "active binary updater" {
		t.Fatalf("manager = %q (%s), want %q (active binary updater)", manager, reason, CursorNative)
	}
	if want := []string{"cursor-agent update --help"}; !slices.Equal(*calls, want) {
		t.Fatalf("probes = %q, want %q", *calls, want)
	}
}

func TestDetectManagerCursorWithoutUpdateSubcommand(t *testing.T) {
	cases := []struct {
		name, output string
		err          error
	}{
		{name: "root help", output: cursorRootHelp},
		{name: "no usage line", output: "Update Cursor Agent to the latest version\n"},
		{name: "empty output"},
		{name: "probe error", output: cursorUpdateHelp, err: errors.New("exit status 1")},
		{name: "timeout", err: context.DeadlineExceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubCursorProbe(t, tc.output, tc.err, "cursor-agent")

			manager, reason := detectManagerWithReason(t.Context(), cursorTool(t))
			if manager != CursorAgent || reason != "tool-specific installer" {
				t.Fatalf("manager = %q (%s), want %q (tool-specific installer)", manager, reason, CursorAgent)
			}
		})
	}
}

func TestDetectManagerCursorIgnoresAliases(t *testing.T) {
	for _, alias := range []string{"cursor", "agent"} {
		t.Run(alias, func(t *testing.T) {
			calls := stubCursorProbe(t, cursorUpdateHelp, nil, alias)

			if manager := DetectManager(t.Context(), cursorTool(t)); manager != CursorAgent {
				t.Fatalf("manager = %q, want %q", manager, CursorAgent)
			}
			if len(*calls) != 0 {
				t.Fatalf("probes = %q, want none", *calls)
			}
		})
	}
}

func TestDetectManagerCursorProbesOncePerDetectionPhase(t *testing.T) {
	calls := stubCursorProbe(t, cursorUpdateHelp, nil, "cursor-agent")

	ctx := withProbeMemo(t.Context())
	for range 2 {
		if manager := DetectManager(ctx, cursorTool(t)); manager != CursorNative {
			t.Fatalf("manager = %q, want %q", manager, CursorNative)
		}
	}
	if len(*calls) != 1 {
		t.Fatalf("probes = %q, want one", *calls)
	}
}

func TestCursorNativeInstallCommand(t *testing.T) {
	stubCursorProbe(t, "", nil, "cursor", "agent")

	cmd := CursorNative.InstallCommand(cursorTool(t))
	if len(cmd.Args) != 2 || commandBase(cmd.Args[0]) != "cursor-agent" || cmd.Args[1] != "update" {
		t.Fatalf("CursorNative.InstallCommand args = %v, want [cursor-agent update]", cmd.Args)
	}
}

func TestCursorNativeIsNotARemoteScript(t *testing.T) {
	if pipeline, ok := CursorNative.remoteScript(); ok {
		t.Fatalf("CursorNative.remoteScript() = %q, want none", pipeline)
	}

	var out bytes.Buffer
	printPlans(&out, []Plan{{Tool: Tool{Name: "Cursor CLI"}, Manager: CursorNative, InstallCommand: []string{"cursor-agent", "update"}}})
	if strings.Contains(out.String(), "remote script") {
		t.Fatalf("plan labels an updater run as a remote script:\n%s", out.String())
	}
}

func TestCursorNativeNoChangeOutput(t *testing.T) {
	if !CursorNative.IsNoChangeOutput("Already on the latest version") {
		t.Fatal("expected latest-version message to be treated as no change")
	}
}

func TestFirstNonEmptyLine(t *testing.T) {
	got := firstNonEmptyLine("\nGitHub Copilot CLI 1.0.65.\nRun 'copilot update' to check for updates.\n")
	if got != "GitHub Copilot CLI 1.0.65." {
		t.Fatalf("firstNonEmptyLine() = %q", got)
	}
}

func TestDetectManagerByPackagePrefix(t *testing.T) {
	tests := []struct {
		pkg  string
		want Manager
	}{
		{pkg: "cargo:uv", want: Cargo},
		{pkg: "go:github.com/foo/bar/cmd/baz", want: GoInstall},
		{pkg: "pip:llm", want: Pip},
	}

	for _, tc := range tests {
		got := DetectManager(t.Context(), Tool{Package: tc.pkg, BinaryName: "dummy"})
		if got != tc.want {
			t.Fatalf("DetectManager(%q) = %q, want %q", tc.pkg, got, tc.want)
		}
	}
}

func TestInstallCommandForExpandedManagers(t *testing.T) {
	cargoCmd := Cargo.InstallCommand(Tool{Package: "cargo:uv"})
	if got := cargoCmd.Args; len(got) != 4 || commandBase(got[0]) != "cargo" || got[1] != "install" || got[2] != "uv" || got[3] != "--locked" {
		t.Fatalf("unexpected cargo command: %v", got)
	}

	goCmd := GoInstall.InstallCommand(Tool{Package: "go:github.com/some/tool/cmd/tool"})
	if got := goCmd.Args; len(got) != 3 || commandBase(got[0]) != "go" || got[1] != "install" || got[2] != "github.com/some/tool/cmd/tool@latest" {
		t.Fatalf("unexpected go install command: %v", got)
	}

	pipCmd := Pip.InstallCommand(Tool{Package: "pip:llm"})
	if got := pipCmd.Args; len(got) != 6 || (commandBase(got[0]) != "python3" && commandBase(got[0]) != "python") || got[1] != "-m" || got[2] != "pip" || got[3] != "install" || got[4] != "--upgrade" || got[5] != "llm" {
		t.Fatalf("unexpected pip command: %v", got)
	}
}

func TestPreferredBinariesIncludesAliases(t *testing.T) {
	got := preferredBinaries(Tool{BinaryName: "cursor-agent", BinaryAliases: []string{"cursor", "agent", "cursor"}})
	want := []string{"cursor-agent", "cursor", "agent"}
	if len(got) != len(want) {
		t.Fatalf("preferredBinaries len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("preferredBinaries[%d] = %q, want %q (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestDetectManagerPrefersBinaryProvenanceOverPackageLists(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "codex" {
			return "/opt/homebrew/bin/codex", nil
		}
		return "", errExecutableNotFound
	}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "brew":
			if len(args) >= 1 && args[0] == "--prefix" {
				return []byte("/opt/homebrew\n"), nil
			}
		case "npm":
			if len(args) >= 2 && args[0] == "prefix" && args[1] == "-g" {
				return []byte("/Users/test/.npm-global\n"), nil
			}
			if len(args) >= 3 && args[0] == "list" {
				return []byte("@openai/codex@1.2.3\n"), nil
			}
		}
		return nil, errExecutableNotFound
	}

	got := DetectManager(t.Context(), Tool{Package: "@openai/codex", BinaryName: "codex", BrewPackage: "codex"})
	if got != Brew {
		t.Fatalf("DetectManager() = %q, want %q", got, Brew)
	}
}

func TestDetectManagerUsesPnpmPrefixOwnership(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "claude" {
			return "/Users/test/Library/pnpm/claude", nil
		}
		return "", errExecutableNotFound
	}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "pnpm":
			if len(args) >= 1 && args[0] == "bin" {
				return []byte("/Users/test/Library/pnpm\n"), nil
			}
		case "npm":
			if len(args) >= 2 && args[0] == "prefix" && args[1] == "-g" {
				return []byte("/Users/test/.npm-global\n"), nil
			}
		}
		return nil, errExecutableNotFound
	}

	got := DetectManager(t.Context(), Tool{Package: "@anthropic-ai/claude-code", BinaryName: "claude"})
	if got != Pnpm {
		t.Fatalf("DetectManager() = %q, want %q", got, Pnpm)
	}
}

func TestDetectManagerUsesNpmNodeModulesSymlinkOwnership(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	home := t.TempDir()
	binDir := filepath.Join(home, ".local", "bin")
	targetDir := filepath.Join(home, ".local", "lib", "node_modules", "@openai", "codex", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(binDir) error = %v", err)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(targetDir) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "codex.js"), []byte("#!/usr/bin/env node\n"), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	linkPath := filepath.Join(binDir, "codex")
	symlinkOrSkip(t, filepath.Join("..", "lib", "node_modules", "@openai", "codex", "bin", "codex.js"), linkPath)

	binaryLookup = func(name string) (string, error) {
		if name == "codex" {
			return linkPath, nil
		}
		return "", errExecutableNotFound
	}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "python3" && len(args) >= 3 && args[0] == "-m" && args[1] == "site" && args[2] == "--user-base" {
			return []byte(filepath.Join(home, ".local") + "\n"), nil
		}
		return nil, errExecutableNotFound
	}

	got := DetectManager(t.Context(), Tool{Package: "@openai/codex", BinaryName: "codex"})
	if got != Npm {
		t.Fatalf("DetectManager() = %q, want %q", got, Npm)
	}
}

func TestDetectManagerUsesGoInstallBinaryOwnership(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "mytool" {
			return filepath.Clean("/home/test/go/bin/mytool"), nil
		}
		return "", errExecutableNotFound
	}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name == "go" && len(args) >= 2 && args[0] == "env" && args[1] == "GOPATH" {
			return []byte("/home/test/go\n"), nil
		}
		return nil, errExecutableNotFound
	}

	got := DetectManager(t.Context(), Tool{Package: "go:github.com/example/mytool", BinaryName: "mytool"})
	if got != GoInstall {
		t.Fatalf("DetectManager() = %q, want %q", got, GoInstall)
	}
}

func TestDetectManagerReturnsUnknownWhenPackageAndProvenanceAreAmbiguous(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	binaryLookup = func(name string) (string, error) {
		if name == "mystery" {
			return "/tmp/mystery", nil
		}
		return "", errExecutableNotFound
	}
	commandOutput = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, errExecutableNotFound
	}

	got := DetectManager(t.Context(), Tool{Package: "mystery-tool", BinaryName: "mystery"})
	if got != Unknown {
		t.Fatalf("DetectManager() = %q, want %q", got, Unknown)
	}
}

func TestResolveManagerForInstallFallsBackToDefaultManager(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	got := ResolveManagerForInstall(t.Context(), Tool{Package: "mystery-tool", BinaryName: "mystery"})
	if got != Npm {
		t.Fatalf("ResolveManagerForInstall(t.Context(), ) = %q, want %q", got, Npm)
	}
}

func TestBuiltInToolManagerSupportMatrix(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()

	// stubManagerDetection hides every backing binary, so npm is unavailable:
	// tools with an official standalone install script resolve to it, while
	// npm-only tools (MiniMax, Command Code) stay on npm for guidance.
	wantByBinary := map[string]Manager{
		"claude":       ClaudeInstaller,
		"commandcode":  Npm,
		"cursor-agent": CursorAgent,
		"opencode":     OpenCodeInstaller,
		"codex":        CodexInstaller,
		"agy":          AntigravityInstaller,
		"copilot":      CopilotInstaller,
		"kimi":         KimiInstaller,
		"qwen":         QwenInstaller,
		"minimax":      Npm,
		"mmx":          Npm,
	}

	for _, tool := range Tools {
		if installerGOOS == "windows" {
			if _, ok := npmFreeInstallerManagers[tool.BinaryName]; ok {
				wantByBinary[tool.BinaryName] = Npm
			}
		}
		want, ok := wantByBinary[tool.BinaryName]
		if !ok {
			t.Fatalf("missing support-matrix expectation for %q", tool.BinaryName)
		}
		if got := ResolveManagerForInstall(t.Context(), tool); got != want {
			t.Fatalf("ResolveManagerForInstall(t.Context(), %s) = %q, want %q", tool.BinaryName, got, want)
		}
	}
}

func TestWindowsMissingNpmKeepsNodeGuidanceForStandaloneCapableTool(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()
	oldGOOS := installerGOOS
	installerGOOS = "windows"
	defer func() { installerGOOS = oldGOOS }()
	tool := Tool{Name: "OpenAI Codex", BinaryName: "codex", Package: "@openai/codex"}
	if manager := ResolveManagerForInstall(t.Context(), tool); manager != Npm {
		t.Fatalf("Windows missing-npm manager = %q, want npm guidance instead of shell installer", manager)
	}
	if manager, why := explainResolvedManager(t.Context(), tool); manager != Npm || why != "npm not found" {
		t.Fatalf("Windows explain manager = %q (%s), want npm not found", manager, why)
	}
}

// TestResolveManagerForInstallKeepsNpmWhenAvailable pins that the standalone
// install scripts are only a fallback: with npm present, the npm default is
// unchanged for every tool.
func TestResolveManagerForInstallKeepsNpmWhenAvailable(t *testing.T) {
	reset := stubManagerDetection(t)
	defer reset()
	binaryLookup = func(name string) (string, error) {
		if name == "npm" {
			return "/usr/local/bin/npm", nil
		}
		return "", errExecutableNotFound
	}

	for _, tool := range Tools {
		if tool.BinaryName == "cursor-agent" || tool.BinaryName == "agy" {
			continue // tool-specific installers, independent of npm
		}
		if got := ResolveManagerForInstall(t.Context(), tool); got != Npm {
			t.Fatalf("ResolveManagerForInstall(t.Context(), %s) = %q, want %q with npm available", tool.BinaryName, got, Npm)
		}
	}
}

func stubManagerDetection(t *testing.T) func() {
	t.Helper()
	origLookup := binaryLookup
	origOutput := commandOutput
	binaryLookup = func(string) (string, error) { return "", errExecutableNotFound }
	commandOutput = func(context.Context, string, ...string) ([]byte, error) { return nil, errExecutableNotFound }
	return func() {
		binaryLookup = origLookup
		commandOutput = origOutput
	}
}
