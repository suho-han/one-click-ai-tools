package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/schedule"
)

// memoryScheduler keeps jobs in memory in place of the platform scheduler.
type memoryScheduler struct {
	jobs map[schedule.Task]schedule.CurrentSchedule
	err  error
}

func (m *memoryScheduler) Enable(task schedule.Task, interval string, hour int) error {
	if m.err != nil {
		return m.err
	}
	if m.jobs == nil {
		m.jobs = map[schedule.Task]schedule.CurrentSchedule{}
	}
	m.jobs[task] = schedule.CurrentSchedule{Enabled: true, Interval: interval, Hour: hour}
	return nil
}

func (m *memoryScheduler) Disable(task schedule.Task) error {
	if m.err != nil {
		return m.err
	}
	delete(m.jobs, task)
	return nil
}

func (m *memoryScheduler) Status(task schedule.Task) (string, error) {
	if m.jobs[task].Enabled {
		return "enabled", nil
	}
	return "disabled", nil
}

func (m *memoryScheduler) Describe(task schedule.Task) (schedule.CurrentSchedule, error) {
	return m.jobs[task], nil
}

// TestMain points the whole package at a throwaway home. Commands under test
// write usage history (~/.oct/state) and repoint a registered menubar
// LaunchAgent (~/Library/LaunchAgents), so a test that forgets
// isolateTestHome must not reach the developer's real files. Likewise
// `oct menubar` replaces a running instance (EOF on stdin means yes), so the
// process lookup is stubbed out to keep the developer's own menubar alive.
func TestMain(m *testing.M) {
	// Tests point the endpoint overrides at local servers.
	os.Setenv("OCT_DEV_ENDPOINTS", "1")
	findMenubarInstancePIDsCmd = func() []int { return nil }
	stopMenubarInstancesCmd = func() (menubarStopResult, error) {
		return menubarStopResult{}, errors.New("tests must not stop real menubar instances")
	}
	// Saving settings can register jobs, so no test reaches launchd or cron.
	noScheduler := func() (schedule.Scheduler, error) { return &memoryScheduler{}, nil }
	configScheduleScheduler, scheduleStatusScheduler = noScheduler, noScheduler
	// Tests re-exec this binary as a helper process and may os.Exit there;
	// those children keep the parent's home instead of leaking their own.
	const isolatedEnv = "OCT_TEST_HOME_ISOLATED"
	if os.Getenv(isolatedEnv) != "" {
		os.Exit(m.Run())
	}

	home, err := os.MkdirTemp("", "oct-cmd-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "create test home:", err)
		os.Exit(1)
	}
	env := map[string]string{isolatedEnv: "1", "HOME": home, "USERPROFILE": home}
	// Go's caches default to paths under HOME. Pin the real ones so tests
	// that shell out to `go run` neither re-download modules nor leave a
	// read-only module cache in the temp home.
	for _, key := range []string{"GOPATH", "GOMODCACHE", "GOCACHE"} {
		if out, err := exec.Command("go", "env", key).Output(); err == nil {
			env[key] = strings.TrimSpace(string(out))
		}
	}
	for key, value := range env {
		if err := os.Setenv(key, value); err != nil {
			fmt.Fprintln(os.Stderr, "set test environment:", err)
			os.Exit(1)
		}
	}
	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintln(os.Stderr, "remove test home:", err)
	}
	os.Exit(code)
}

// allowConfigPicker lets a test drive the config picker without a terminal.
func allowConfigPicker(t *testing.T) {
	t.Helper()
	orig := configPickerAvailable
	t.Cleanup(func() { configPickerAvailable = orig })
	configPickerAvailable = func(*cobra.Command) bool { return true }
}
