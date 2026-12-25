//go:build darwin && cgo

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suho-han/one-click-ai-tools/internal/schedule"
)

// stubDaemonSeams points the launchd-effect seams at recording stubs and
// restores them on cleanup. It returns the recorded launch items per call.
func stubDaemonSeams(t *testing.T) (enabled, installed *[]schedule.LaunchItem, disabled *[]string) {
	t.Helper()
	origEnable := enableLaunchItemCmd
	origInstall := installLaunchItemCmd
	origDisable := disableLaunchItemCmd
	origStatus := launchItemStatusCmd
	origPIDs := findMenubarInstancePIDsCmd
	t.Cleanup(func() {
		enableLaunchItemCmd = origEnable
		installLaunchItemCmd = origInstall
		disableLaunchItemCmd = origDisable
		launchItemStatusCmd = origStatus
		findMenubarInstancePIDsCmd = origPIDs
	})

	enabledItems := &[]schedule.LaunchItem{}
	installedItems := &[]schedule.LaunchItem{}
	disabledLabels := &[]string{}
	enableLaunchItemCmd = func(item schedule.LaunchItem) error {
		*enabledItems = append(*enabledItems, item)
		return nil
	}
	installLaunchItemCmd = func(item schedule.LaunchItem) error {
		*installedItems = append(*installedItems, item)
		return nil
	}
	disableLaunchItemCmd = func(label string) error {
		*disabledLabels = append(*disabledLabels, label)
		return nil
	}
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{}, nil
	}
	findMenubarInstancePIDsCmd = func() []int { return nil }
	return enabledItems, installedItems, disabledLabels
}

func TestMenubarDaemonLabelPerTrack(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	if got := menubarDaemonLabel(currentMenubarTrack()); got != stableMenubarDaemonLabel {
		t.Fatalf("stable label = %q, want %q", got, stableMenubarDaemonLabel)
	}

	stubMenubarTrack(t, "0.1.6-beta.1")
	if got := menubarDaemonLabel(currentMenubarTrack()); got != betaMenubarDaemonLabel {
		t.Fatalf("beta label = %q, want %q", got, betaMenubarDaemonLabel)
	}
}

func TestEnableMenubarDaemonStartsHelperWhenIdle(t *testing.T) {
	helperPath := pointMenubarHelperAtFake(t)
	stubMenubarTrack(t, "0.1.6")
	enabled, installed, _ := stubDaemonSeams(t)

	var out bytes.Buffer
	if err := enableMenubarDaemon(&out); err != nil {
		t.Fatalf("enableMenubarDaemon: %v", err)
	}

	if len(*enabled) != 1 {
		t.Fatalf("EnableLaunchItem calls = %d, want 1", len(*enabled))
	}
	if len(*installed) != 0 {
		t.Fatalf("idle enable must load (Enable), not only install; got %d Install calls", len(*installed))
	}
	item := (*enabled)[0]
	if item.Label != stableMenubarDaemonLabel {
		t.Fatalf("label = %q, want %q", item.Label, stableMenubarDaemonLabel)
	}
	if len(item.ProgramArguments) != 1 || item.ProgramArguments[0] != helperPath {
		t.Fatalf("program arguments = %v, want [%s]", item.ProgramArguments, helperPath)
	}
	if item.Environment["OCT_MENUBAR_OCT_PATH"] == "" {
		t.Fatal("OCT_MENUBAR_OCT_PATH not pinned to the running oct")
	}
	if !strings.Contains(item.Environment["PATH"], filepath.Dir(helperPath)) {
		t.Fatalf("PATH env %q missing helper dir %s", item.Environment["PATH"], filepath.Dir(helperPath))
	}
	if !strings.Contains(out.String(), "starts at login, running now") {
		t.Fatalf("output = %q, want the running-now confirmation", out.String())
	}
}

func TestEnableMenubarDaemonAlreadyRunningWritesPlistOnly(t *testing.T) {
	pointMenubarHelperAtFake(t)
	stubMenubarTrack(t, "0.1.6")
	enabled, installed, _ := stubDaemonSeams(t)
	findMenubarInstancePIDsCmd = func() []int { return []int{4242} }

	var out bytes.Buffer
	if err := enableMenubarDaemon(&out); err != nil {
		t.Fatalf("enableMenubarDaemon: %v", err)
	}

	if len(*installed) != 1 {
		t.Fatalf("InstallLaunchItem calls = %d, want 1 (loading would add a second status item)", len(*installed))
	}
	if len(*enabled) != 0 {
		t.Fatalf("EnableLaunchItem calls = %d, want 0 while an instance is running", len(*enabled))
	}
	if !strings.Contains(out.String(), "will also start at the next login") {
		t.Fatalf("output = %q, want the next-login note", out.String())
	}
}

func TestEnableMenubarDaemonRequiresInstalledHelper(t *testing.T) {
	// The beta track skips source-tree helper search, so an empty HOME and
	// PATH make resolution fail deterministically even inside the repo.
	stubMenubarTrack(t, "0.1.6-beta.1")
	stubDaemonSeams(t)
	t.Setenv("OCT_MENUBAR_HELPER_PATH", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")

	var out bytes.Buffer
	err := enableMenubarDaemon(&out)
	if err == nil || !strings.Contains(err.Error(), "oct menubar install-helper") {
		t.Fatalf("error = %v, want the install-helper guidance", err)
	}
}

func TestDisableMenubarDaemon(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	_, _, disabled := stubDaemonSeams(t)

	var out bytes.Buffer
	if err := disableMenubarDaemon(&out, false); err != nil {
		t.Fatalf("disableMenubarDaemon: %v", err)
	}
	if len(*disabled) != 1 || (*disabled)[0] != stableMenubarDaemonLabel {
		t.Fatalf("disabled labels = %v, want [%s]", *disabled, stableMenubarDaemonLabel)
	}
	if !strings.Contains(out.String(), "keeps running") {
		t.Fatalf("output = %q, want the manual-instance note", out.String())
	}
}

func TestDisableMenubarDaemonKeepRunning(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	_, _, disabled := stubDaemonSeams(t)
	var removed []string
	original := removeLaunchItemCmd
	t.Cleanup(func() { removeLaunchItemCmd = original })
	removeLaunchItemCmd = func(label string) error {
		removed = append(removed, label)
		return nil
	}
	if err := disableMenubarDaemon(&bytes.Buffer{}, true); err != nil {
		t.Fatal(err)
	}
	if len(*disabled) != 0 || len(removed) != 1 || removed[0] != stableMenubarDaemonLabel {
		t.Fatalf("disabled = %v, removed = %v", *disabled, removed)
	}
}

func TestMenubarDaemonSummary(t *testing.T) {
	_, _, _ = stubDaemonSeams(t)
	stubMenubarTrack(t, "0.1.6")
	cases := []struct {
		name  string
		state schedule.LaunchItemState
		want  string
	}{
		{"installed and loaded", schedule.LaunchItemState{Installed: true, Loaded: true}, "enabled (com.oct.menubar, loaded)"},
		{"installed but unloaded", schedule.LaunchItemState{Installed: true}, "enabled (com.oct.menubar, starts at next login)"},
		{"source-tree build", schedule.LaunchItemState{Installed: true, Loaded: true, Program: "/src/macos/OctMenubar/.build/debug/OctMenubarApp"}, "enabled (com.oct.menubar, loaded); it starts a source-tree build, /src/macos/OctMenubar/.build/debug/OctMenubarApp: run 'oct menubar install-helper', then 'oct menubar daemon enable'"},
		{"not installed", schedule.LaunchItemState{}, "disabled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) { return tc.state, nil }
			if got := menubarDaemonSummary(); got != tc.want {
				t.Fatalf("menubarDaemonSummary() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMenubarDaemonSummarySurfacesErrors(t *testing.T) {
	_, _, _ = stubDaemonSeams(t)
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{}, os.ErrPermission
	}
	if got := menubarDaemonSummary(); !strings.HasPrefix(got, "unknown (") {
		t.Fatalf("menubarDaemonSummary() = %q, want an unknown(...) report", got)
	}
}

func TestMenubarDoctorIncludesDaemon(t *testing.T) {
	pointMenubarHelperAtFake(t)
	stubMenubarHelperVersion(t, "0.1.6")
	stubMenubarTrack(t, "0.1.6")
	_, _, _ = stubDaemonSeams(t)
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{Installed: true, Loaded: true}, nil
	}

	report, err := collectMenubarDoctorReport()
	if err != nil {
		t.Fatalf("collectMenubarDoctorReport: %v", err)
	}
	if !strings.Contains(report.Daemon, "enabled") {
		t.Fatalf("doctor daemon = %q, want an enabled status", report.Daemon)
	}
}

func TestMenubarDaemonCommandRendersStatus(t *testing.T) {
	_, _, _ = stubDaemonSeams(t)
	stubMenubarTrack(t, "0.1.6")
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{Installed: true}, nil
	}

	var out bytes.Buffer
	menubarDaemonCmd.SetOut(&out)
	if err := menubarDaemonCmd.RunE(menubarDaemonCmd, nil); err != nil {
		t.Fatalf("daemon RunE: %v", err)
	}
	if !strings.Contains(out.String(), "enabled (com.oct.menubar, starts at next login)") {
		t.Fatalf("output = %q, want the status line", out.String())
	}
}

func TestMenubarDaemonStatusJSON(t *testing.T) {
	_, _, _ = stubDaemonSeams(t)
	stubMenubarTrack(t, "0.1.6")
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{Installed: true, Loaded: true}, nil
	}

	payload, err := menubarDaemonStatusJSON()
	if err != nil {
		t.Fatalf("menubarDaemonStatusJSON: %v", err)
	}
	want := `{"enabled":true,"loaded":true,"label":"com.oct.menubar"}`
	if payload != want {
		t.Fatalf("status json = %s, want %s", payload, want)
	}
}

func TestMenubarDaemonCommandJSONFlag(t *testing.T) {
	_, _, _ = stubDaemonSeams(t)
	stubMenubarTrack(t, "0.1.6")
	launchItemStatusCmd = func(string) (schedule.LaunchItemState, error) {
		return schedule.LaunchItemState{}, nil
	}
	origJSON := menubarDaemonJSON
	menubarDaemonJSON = true
	t.Cleanup(func() { menubarDaemonJSON = origJSON })

	var out bytes.Buffer
	menubarDaemonCmd.SetOut(&out)
	if err := menubarDaemonCmd.RunE(menubarDaemonCmd, nil); err != nil {
		t.Fatalf("daemon RunE --json: %v", err)
	}
	if !strings.Contains(out.String(), `"enabled":false`) {
		t.Fatalf("output = %q, want the JSON payload", out.String())
	}
}

func TestMenubarDefaultCommandEnablesDaemonWhenHelperPresent(t *testing.T) {
	pointMenubarHelperAtFake(t)
	stubMenubarTrack(t, "0.1.6")
	enabled, _, _ := stubDaemonSeams(t)
	origDetached := startMenubarDetachedCommand
	detachedCalls := 0
	startMenubarDetachedCommand = func() error { detachedCalls++; return nil }
	t.Cleanup(func() { startMenubarDetachedCommand = origDetached })

	var out bytes.Buffer
	menubarCmd.SetOut(&out)
	if err := runMenubarDefaultCommand(menubarCmd); err != nil {
		t.Fatalf("runMenubarDefaultCommand: %v", err)
	}
	if len(*enabled) != 1 {
		t.Fatalf("EnableLaunchItem calls = %d, want 1 (the default registers at login)", len(*enabled))
	}
	if detachedCalls != 0 {
		t.Fatalf("legacy detached start calls = %d, want 0 when a helper is installed", detachedCalls)
	}
	if !strings.Contains(out.String(), "starts at login, running now") {
		t.Fatalf("output = %q, want the running-now confirmation", out.String())
	}
}

func TestMenubarDefaultCommandFallsBackToLegacyWithoutHelper(t *testing.T) {
	// The beta track skips source-tree helper search, so an empty HOME and
	// PATH make resolution fail deterministically even inside the repo.
	stubMenubarTrack(t, "0.1.6-beta.1")
	_, _, _ = stubDaemonSeams(t)
	t.Setenv("OCT_MENUBAR_HELPER_PATH", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	origDetached := startMenubarDetachedCommand
	detachedCalls := 0
	startMenubarDetachedCommand = func() error { detachedCalls++; return nil }
	t.Cleanup(func() { startMenubarDetachedCommand = origDetached })

	var out bytes.Buffer
	menubarCmd.SetOut(&out)
	if err := runMenubarDefaultCommand(menubarCmd); err != nil {
		t.Fatalf("runMenubarDefaultCommand: %v", err)
	}
	if detachedCalls != 1 {
		t.Fatalf("legacy detached start calls = %d, want 1 (no helper to register)", detachedCalls)
	}
	if !strings.Contains(out.String(), "install-helper") {
		t.Fatalf("output = %q, want the install-helper pointer", out.String())
	}
}

// TestMenubarDaemonRegistersInstalledHelperOnly pins that nothing found
// through the current directory or a source tree reaches the LaunchAgent, even
// with the developer opt-in set.
func TestMenubarDaemonRegistersInstalledHelperOnly(t *testing.T) {
	sourceBuild := filepath.Join("macos", "OctMenubar", ".build", "release", stableHelperName)
	cases := []struct {
		name string
		env  func(root string) map[string]string
	}{
		{"default", func(string) map[string]string { return nil }},
		{"dev opt-in", func(string) map[string]string { return map[string]string{"OCT_MENUBAR_DEV": "1"} }},
		{"relative PATH", func(string) map[string]string { return map[string]string{"PATH": "."} }},
		{"relative override", func(string) map[string]string {
			return map[string]string{"OCT_MENUBAR_HELPER_PATH": stableHelperName}
		}},
		{"source-tree override", func(root string) map[string]string {
			return map[string]string{"OCT_MENUBAR_HELPER_PATH": filepath.Join(root, sourceBuild)}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubMenubarTrack(t, "0.1.6")
			enabled, installed, _ := stubDaemonSeams(t)
			root := chdirSourceCheckout(t, "")
			t.Setenv("HOME", t.TempDir())
			t.Setenv("PATH", "")
			t.Setenv("OCT_MENUBAR_DEV", "")
			t.Setenv("OCT_MENUBAR_HELPER_PATH", "")
			for key, value := range tc.env(root) {
				t.Setenv(key, value)
			}

			err := enableMenubarDaemon(&bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), "oct menubar install-helper") || !strings.Contains(err.Error(), "OCT_MENUBAR_DEV=1") {
				t.Errorf("error = %v, want install guidance naming the dev switch", err)
			}
			if len(*enabled) != 0 || len(*installed) != 0 {
				t.Errorf("registered a CWD-derived helper: enabled %v, installed %v", *enabled, *installed)
			}
		})
	}
}

func TestMenubarDaemonDevOptInStillRegistersInstalledHelper(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	enabled, _, _ := stubDaemonSeams(t)
	chdirSourceCheckout(t, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("OCT_MENUBAR_HELPER_PATH", "")
	t.Setenv("OCT_MENUBAR_DEV", "1")
	want := menubarHelperBundleExecutable(filepath.Join(home, ".local", "bin"), stableHelperName)
	writeFakeHelper(t, want, "INSTALLED")

	if err := enableMenubarDaemon(&bytes.Buffer{}); err != nil {
		t.Fatalf("enableMenubarDaemon: %v", err)
	}
	if len(*enabled) != 1 || (*enabled)[0].ProgramArguments[0] != want {
		t.Fatalf("enabled = %v, want only the installed helper %q", *enabled, want)
	}
}

// The opt-in launches the source-tree helper detached: no registration, and
// the single-instance check runs because launchd is not there to do it.
func TestMenubarDefaultCommandDevHelperIsNotRegistered(t *testing.T) {
	stubMenubarTrack(t, "0.1.6")
	enabled, installed, _ := stubDaemonSeams(t)
	chdirSourceCheckout(t, "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	t.Setenv("OCT_MENUBAR_HELPER_PATH", "")
	t.Setenv("OCT_MENUBAR_DEV", "1")
	origDetached := startMenubarDetachedCommand
	detachedCalls := 0
	startMenubarDetachedCommand = func() error { detachedCalls++; return nil }
	t.Cleanup(func() { startMenubarDetachedCommand = origDetached })

	var out bytes.Buffer
	menubarCmd.SetOut(&out)
	if err := runMenubarDefaultCommand(menubarCmd); err != nil {
		t.Fatalf("runMenubarDefaultCommand: %v", err)
	}
	if detachedCalls != 1 || len(*enabled) != 0 || len(*installed) != 0 {
		t.Fatalf("detached = %d, enabled = %v, installed = %v; want one detached start and no registration", detachedCalls, *enabled, *installed)
	}
	if strings.Contains(out.String(), "legacy") || !strings.Contains(out.String(), "not registered") {
		t.Fatalf("output = %q, want the not-registered note without a legacy warning", out.String())
	}
}
