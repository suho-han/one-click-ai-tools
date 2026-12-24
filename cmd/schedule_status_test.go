package cmd

import (
	"bytes"
	"errors"
	"testing"

	"github.com/suho-han/one-click-ai-tools/internal/schedule"
)

// schedStatusRun runs a read-only schedule command against a fake scheduler.
func schedStatusRun(t *testing.T, fake *fakeConfigScheduler, args ...string) string {
	t.Helper()
	orig := scheduleStatusScheduler
	t.Cleanup(func() { scheduleStatusScheduler = orig })
	scheduleStatusScheduler = func() (schedule.Scheduler, error) { return fake, nil }
	cfgPath := writeTempConfig(t)
	viperResetForTest(t)

	var stdout, stderr bytes.Buffer
	if code := runCLI(append([]string{"--config", cfgPath}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
	return stdout.String()
}

func TestScheduleStatusReportsProblem(t *testing.T) {
	const first = "Schedule status (agent-update): enabled\n"
	broken := func(interval string, hour int, problem string) schedule.CurrentSchedule {
		return schedule.CurrentSchedule{Enabled: true, Interval: interval, Hour: hour, Problem: problem}
	}
	for _, tc := range []struct {
		name  string
		state schedule.CurrentSchedule
		err   error
		want  string
	}{
		{"healthy", broken("daily", 9, ""), nil, first},
		{"disabled", schedule.CurrentSchedule{}, nil, "Schedule status (agent-update): disabled\n"},
		{"describe error", broken("daily", 9, "program not found: /x/oct"), errors.New("unreadable"), first},
		{"missing program", broken("daily", 7, "program not found: /x/oct"), nil,
			first + "Problem: program not found: /x/oct. Run `oct schedule enable --task agent-update --interval daily --hour 7` to register the current oct path.\n"},
		{"missing program, subdaily", broken("6h", 0, "program not found: /x/oct"), nil,
			first + "Problem: program not found: /x/oct. Run `oct schedule enable --task agent-update --interval 6h` to register the current oct path.\n"},
		{"missing program, unknown interval", broken("", 0, "program not found: /x/oct"), nil,
			first + "Problem: program not found: /x/oct. Run `oct schedule enable --task agent-update` with your --interval and --hour to register the current oct path.\n"},
		{"failed run", broken("daily", 9, "last run exited with status 1"), nil,
			first + "Problem: last run exited with status 1. Check ~/.oct/logs/agent-update.log for the cause.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeConfigScheduler{current: tc.state, describeErr: tc.err}
			if got := schedStatusRun(t, fake, "schedule", "--task", "agent-update"); got != tc.want {
				t.Fatalf("output = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScheduleConfigShowReportsProblem(t *testing.T) {
	args := []string{"schedule", "config", "--task", "session-refresh"}
	healthy := schedStatusRun(t, &fakeConfigScheduler{current: schedule.CurrentSchedule{Enabled: true}}, args...)
	got := schedStatusRun(t, &fakeConfigScheduler{current: schedule.CurrentSchedule{Enabled: true, Problem: "last run exited with status 2"}}, args...)
	want := healthy + "Problem: last run exited with status 2. Check ~/.oct/logs/session-refresh.log for the cause.\n"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
