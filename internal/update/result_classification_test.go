package update

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// stubFailingAgy installs an `agy` whose `update` prints message and exits 1.
func stubFailingAgy(t *testing.T, message string) {
	t.Helper()
	binDir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("OCT_UPDATE_TEST_PROCESS", "1")
		t.Setenv("OCT_UPDATE_TEST_VERSION", "1.0.0")
		t.Setenv("OCT_UPDATE_TEST_INSTALL_ERROR", message)
	}
	writeStubExecutable(t, filepath.Join(binDir, executableName("agy")),
		"if [ \"$1\" = update ]; then echo '"+message+"'; exit 1; fi\necho '1.0.0'\n")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunCountsFailedVersionFetchAsFailure(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		setTestHome(t, t.TempDir())
		stubManagersOnPath(t, "", "")
		stubFailingAgy(t, "Failed to fetch latest version")
		setAgentUpdateTools(t, []string{"agy"})

		var out bytes.Buffer
		err := Run(t.Context(), Options{JSON: jsonMode, Only: []string{"agy"}, Input: strings.NewReader(""), Output: &out})
		if err == nil || !strings.Contains(err.Error(), "1 tool(s) failed") {
			t.Errorf("json=%v: Run() error = %v, want 1 tool failure:\n%s", jsonMode, err, out.String())
		}
		if jsonMode {
			events := decodeEventLines(t, out.String())
			assertEventKinds(t, events, "run_start", "tool_start", "tool_done", "run_done")
			if events[2].Status != EventStatusFailed || events[3].Failed != 1 {
				t.Errorf("events = %+v, %+v, want failed", events[2], events[3])
			}
		} else if !strings.Contains(out.String(), "✗ Failed") || strings.Contains(out.String(), "Already up to date") {
			t.Errorf("human output should report the failure:\n%s", out.String())
		}
	}
}

// stubBrewTool makes MiniMax look brew-managed, with a brew stub running body
// and an `mmx --version` printing version.
func stubBrewTool(t *testing.T, body, version string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stubs")
	}
	setTestHome(t, t.TempDir())
	stubManagersOnPath(t, "", "")
	binDir := t.TempDir()
	writeStubExecutable(t, filepath.Join(binDir, "brew"), body)
	writeStubExecutable(t, filepath.Join(binDir, "mmx"), "echo '"+version+"'\n")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cellar := filepath.Join(t.TempDir(), "Cellar", "fake", "mmx")
	origLookup := binaryLookup
	binaryLookup = func(name string) (string, error) {
		switch name {
		case "mmx":
			return cellar, nil
		case "brew":
			return filepath.Join(binDir, "brew"), nil
		}
		return "", errExecutableNotFound
	}
	t.Cleanup(func() { binaryLookup = origLookup })
	setAgentUpdateTools(t, []string{"minimax"})
}

func TestVersionCheckFlagsRevisionAndPrefixedVersions(t *testing.T) {
	cases := []struct {
		name, listed, binaryVersion, latest string
		want                                bool
	}{
		{name: "brew revision bump", listed: "1.2.3_1", latest: "1.2.3_2", want: true},
		{name: "first brew revision", listed: "1.2.3", latest: "1.2.3_1", want: true},
		{name: "newer release than revision", listed: "1.2.3_1", latest: "1.2.4", want: true},
		{name: "same revision", listed: "1.2.3_1", latest: "1.2.3_1", want: false},
		{name: "name prefix", binaryVersion: "codex-cli 0.50.0", latest: "0.51.0", want: true},
		{name: "name suffix", binaryVersion: "2.1.288 (Claude Code)", latest: "2.1.289", want: true},
		{name: "sentence", binaryVersion: "GitHub Copilot CLI 1.0.65.", latest: "1.0.66", want: true},
		{name: "prefixed and current", binaryVersion: "codex-cli 0.51.0", latest: "0.51.0", want: false},
		{name: "words around latest", binaryVersion: "1.0.0", latest: "notice 9.9.9", want: false},
		{name: "no version", binaryVersion: "unknown build", latest: "0.51.0", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list := "exit 1"
			if tc.listed != "" {
				list = "echo 'mmx " + tc.listed + "'"
			}
			stubBrewTool(t, "case \"$1\" in\nlist) "+list+" ;;\n"+
				"outdated) echo '{\"formulae\":[{\"name\":\"mmx\",\"current_version\":\""+tc.latest+"\"}],\"casks\":[]}' ;;\n"+
				"*) exit 1 ;;\nesac\n", tc.binaryVersion)

			var out bytes.Buffer
			if err := RunVersionCheck(t.Context(), Options{JSON: true, Only: []string{"minimax"}, Output: &out}); err != nil {
				t.Fatalf("RunVersionCheck() error = %v", err)
			}
			check := decodeEventLines(t, out.String())[1]
			if check.Manager != string(Brew) || check.Outdated == nil || *check.Outdated != tc.want {
				t.Fatalf("tool_check = %+v (outdated=%v), want brew outdated=%v", check, check.Outdated != nil && *check.Outdated, tc.want)
			}
		})
	}
}

func TestVersionCheckNpmErrorObjectIsNotLatest(t *testing.T) {
	const npmError = "echo '{\"error\":{\"code\":\"ENOTFOUND\",\"summary\":\"request to registry failed\",\"detail\":\"\"}}'\nexit 1"
	for _, registry := range []string{"", "2.0.0"} {
		setTestHome(t, t.TempDir())
		stubCheckManagersOnPath(t, npmError, registry)
		setAgentUpdateTools(t, []string{"minimax"})

		var out bytes.Buffer
		if err := RunVersionCheck(t.Context(), Options{JSON: true, Only: []string{"minimax"}, Output: &out}); err != nil {
			t.Fatalf("RunVersionCheck() error = %v", err)
		}
		check := decodeEventLines(t, out.String())[1]
		if check.LatestKnown == nil || *check.LatestKnown != (registry != "") || check.VersionLatest != registry {
			t.Errorf("registry %q: latest_known=%v version_latest=%q", registry, check.LatestKnown != nil && *check.LatestKnown, check.VersionLatest)
		}
	}
}

// The EACCES fallback installs under ~/.local, so the result must be read from
// that copy rather than from the untouched global one.
func TestRunVerifiesTheCopyInstalledByPermissionFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell stubs")
	}
	for _, tc := range []struct {
		name     string
		shadowed bool
	}{{name: "local copy active"}, {name: "global copy still active", shadowed: true}} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			setTestHome(t, home)
			stubManagersOnPath(t, "", "")
			// Keep the machine's own python3/go probes out of manager detection.
			t.Cleanup(stubManagerDetection(t))
			binDir := t.TempDir()
			installed := filepath.Join(binDir, "installed")
			writeStubExecutable(t, filepath.Join(binDir, "npm"), "case \"$*\" in\n"+
				"list*--prefix*) if [ -f '"+installed+"' ]; then echo 'mmx-cli@2.0.0'; fi ;;\n"+
				"list*) echo 'mmx-cli@1.0.0' ;;\n"+
				"install*--prefix*) : > '"+installed+"' ;;\n"+
				"install*) echo 'npm error EACCES permission denied'; exit 1 ;;\n"+
				"prefix*) exit 1 ;;\n"+
				"esac\n")
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			active := filepath.Join(home, ".local", "bin", "mmx")
			if tc.shadowed {
				active = "/opt/global/bin/mmx"
			}
			origLookup := binaryLookup
			binaryLookup = func(name string) (string, error) {
				switch name {
				case "mmx":
					return active, nil
				case "npm":
					return filepath.Join(binDir, "npm"), nil
				}
				return "", errExecutableNotFound
			}
			t.Cleanup(func() { binaryLookup = origLookup })
			setAgentUpdateTools(t, []string{"minimax"})

			// The first run creates the local copy; the second finds it current.
			for _, want := range []string{"✓ Updated successfully", "✓ Already up to date"} {
				var out bytes.Buffer
				if err := Run(t.Context(), Options{Only: []string{"minimax"}, Input: strings.NewReader(""), Output: &out}); err != nil {
					t.Fatalf("Run() error = %v:\n%s", err, out.String())
				}
				if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "(2.0.0)") {
					t.Fatalf("output should report %q:\n%s", want, out.String())
				}
				if got := strings.Contains(out.String(), "PATH still resolves /opt/global/bin/mmx"); got != tc.shadowed {
					t.Fatalf("shadowed-copy note = %v, want %v:\n%s", got, tc.shadowed, out.String())
				}
			}
		})
	}
}

func TestRunBoundsBrewUpdate(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("brew update only runs on macOS")
	}
	// sleep is a child of the stub shell, so it keeps the output pipe open after
	// the shell is killed.
	stubBrewTool(t, "case \"$1\" in\nupdate) sleep 4 ;;\nlist) echo 'mmx 1.0.0' ;;\nesac\nexit 0\n", "1.0.0")
	origTimeout, origDelay := brewUpdateTimeout, brewUpdateWaitDelay
	brewUpdateTimeout, brewUpdateWaitDelay = 200*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { brewUpdateTimeout, brewUpdateWaitDelay = origTimeout, origDelay })

	var out bytes.Buffer
	start := time.Now()
	if err := Run(t.Context(), Options{JSON: true, Only: []string{"minimax"}, Input: strings.NewReader(""), Output: &out}); err != nil {
		t.Fatalf("Run() error = %v:\n%s", err, out.String())
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Run() took %v, want brew update cut off by its deadline", elapsed)
	}
}

func TestNoChangeDespiteError(t *testing.T) {
	cases := []struct {
		manager Manager
		output  string
		want    bool
	}{
		{ClaudeNative, "Already up to date", true},
		{CopilotNative, "You are already on the latest version.", true},
		{AntigravityUpdater, "No update available", true},
		{CursorNative, "Already up to date", false},
		{Brew, "Warning: codex 1.2.3 already installed", true},
		{Brew, "Error: codex 1.2.3 already installed", true}, // Homebrew before 2.2.0
		{Brew, "Error: codex 1.2.3 already installed\nError: permission denied", false},
		{Cargo, "Ignored package `uv v1.0.0` is already installed", true},
		{ClaudeNative, "Failed to fetch latest version", false},
		{ClaudeNative, "latest version: 2.0.0", false},
		{ClaudeNative, "Already up to date\nError: EPERM", false},
		{OpenCodeNative, "could not check whether you are already up to date", false},
		{Brew, "Warning: codex 1.2.3 already installed\nError: permission denied", false},
		{Npm, "up to date", false},
		{Pip, "Requirement already satisfied: requests", false},
	}
	for _, tc := range cases {
		if got := tc.manager.noChangeDespiteError(tc.output); got != tc.want {
			t.Errorf("%s.noChangeDespiteError(%q) = %v, want %v", tc.manager, tc.output, got, tc.want)
		}
	}
}
