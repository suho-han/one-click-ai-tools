//go:build !windows

package schedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeLaunchctl puts a launchctl on PATH that logs its arguments and fails to
// load any plist containing "StartInterval".
func fakeLaunchctl(t *testing.T) (home string, calls func() string) {
	t.Helper()
	home = t.TempDir()
	log := filepath.Join(home, "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n" +
		"if [ \"$1\" = load ] && /usr/bin/grep -q StartInterval \"$2\"; then exit 1; fi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(home, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home)
	oldHome := homeDirPath
	t.Cleanup(func() { homeDirPath = oldHome })
	homeDirPath = func() (string, error) { return home, nil }
	return home, func() string {
		data, _ := os.ReadFile(log)
		return string(data)
	}
}

func TestMacOSFailedEnableRestoresPreviousAgent(t *testing.T) {
	for _, previous := range []string{"", "a custom agent"} {
		home, calls := fakeLaunchctl(t)
		m := &MacOS{LabelPrefix: "com.oct"}
		path := launchAgentPath(home, m.LabelPrefix, SessionRefreshTask)
		if previous != "" {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(previous), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.Enable(SessionRefreshTask, SixHourInterval, 9); err == nil {
			t.Fatal("expected a load failure")
		}
		data, err := os.ReadFile(path)
		if previous == "" && !os.IsNotExist(err) || string(data) != previous {
			t.Fatalf("agent after the failure = %q, %v; want %q", data, err, previous)
		}
		if loads := strings.Count(calls(), "load "+path); previous != "" && loads != 3 {
			t.Fatalf("calls = %q, want unload, load and reload", calls())
		}
	}
}

func TestMacOSDisableUnloadsJobWithoutPlist(t *testing.T) {
	_, calls := fakeLaunchctl(t)
	oldList := launchctlList
	t.Cleanup(func() { launchctlList = oldList })
	launchctlList = func(string) (bool, error) { return !strings.Contains(calls(), "remove"), nil }
	m := &MacOS{LabelPrefix: "com.oct"}
	if err := m.Disable(SessionRefreshTask); err != nil {
		t.Fatal(err)
	}
	if want := "remove " + launchAgentLabel(m.LabelPrefix, SessionRefreshTask) + "\n"; calls() != want {
		t.Fatalf("calls = %q, want %q", calls(), want)
	}
}
