package schedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubLastExitStatus(t *testing.T, status int, ok bool) {
	t.Helper()
	orig := launchctlLastExitStatus
	t.Cleanup(func() { launchctlLastExitStatus = orig })
	launchctlLastExitStatus = func(string) (int, bool) { return status, ok }
}

// writeTestAgent installs a plist, rendered like Enable does, under a temp home.
func writeTestAgent(t *testing.T, binaryPath string) *MacOS {
	t.Helper()
	origHome := homeDirPath
	t.Cleanup(func() { homeDirPath = origHome })
	home := t.TempDir()
	homeDirPath = func() (string, error) { return home, nil }
	stubLastExitStatus(t, 0, true)

	m := &MacOS{LabelPrefix: "com.oct"}
	plistPath := launchAgentPath(home, m.LabelPrefix, AgentUpdateTask)
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(plistPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := renderLaunchAgentPlist(f, launchAgentTemplateData{
		Label:      launchAgentLabel(m.LabelPrefix, AgentUpdateTask),
		BinaryPath: binaryPath,
		Command:    string(AgentUpdateTask),
		Interval:   DailyInterval,
		Hour:       9,
		LogPath:    filepath.Join(home, "oct.log"),
	}); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMacOSDescribeDistinguishesMissingProgram(t *testing.T) {
	healthyBin := filepath.Join(t.TempDir(), "oct")
	if err := os.WriteFile(healthyBin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	healthy, err := writeTestAgent(t, healthyBin).Describe(AgentUpdateTask)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := writeTestAgent(t, filepath.Join(t.TempDir(), "gone")).Describe(AgentUpdateTask)
	if err != nil {
		t.Fatal(err)
	}
	if healthy == broken {
		t.Fatalf("broken job reported like a healthy one: %+v", broken)
	}
	if healthy.Problem != "" || !broken.Enabled || !strings.HasPrefix(broken.Problem, "program not found: ") {
		t.Fatalf("healthy = %+v, broken = %+v", healthy, broken)
	}
}

func TestMacOSDescribeReportsLastExitStatus(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "oct")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status int
		ok     bool
		want   string
	}{
		{0, true, ""},
		{256, true, "last run exited with status 1"},
		{9, true, "last run was terminated by signal 9"},
		{256, false, ""}, // not loaded or unreadable
	} {
		m := writeTestAgent(t, bin)
		stubLastExitStatus(t, tc.status, tc.ok)
		state, err := m.Describe(AgentUpdateTask)
		if err != nil || !state.Enabled || state.Problem != tc.want {
			t.Errorf("status %d/%v: Describe() = %+v, %v; want Problem %q", tc.status, tc.ok, state, err, tc.want)
		}
	}
}

// A bare program name is resolved by launchd, so it must not be reported missing.
func TestMacOSDescribeIgnoresRelativeProgram(t *testing.T) {
	state, err := writeTestAgent(t, "oct").Describe(AgentUpdateTask)
	if err != nil || state.Problem != "" {
		t.Fatalf("Describe() = %+v, %v", state, err)
	}
}

func TestParseLastExitStatus(t *testing.T) {
	sample := "{\n\t\"Label\" = \"com.oct.agent-update\";\n\t\"LastExitStatus\" = 256;\n};\n"
	if got, ok := parseLastExitStatus(sample); !ok || got != 256 {
		t.Fatalf("parseLastExitStatus() = %d, %v", got, ok)
	}
	if _, ok := parseLastExitStatus("{\n};\n"); ok {
		t.Fatal("missing field must not parse")
	}
}
