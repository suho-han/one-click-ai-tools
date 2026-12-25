//go:build !windows

package schedule

import (
	"testing"
)

// stubCrontab serves content as the crontab and captures what gets written.
func stubCrontab(t *testing.T, content string) *string {
	t.Helper()
	origExec, origHome := executablePath, homeDirPath
	origList, origWrite, origRemove := linuxCrontabList, linuxCrontabWrite, linuxCrontabRemove
	t.Cleanup(func() {
		executablePath, homeDirPath = origExec, origHome
		linuxCrontabList, linuxCrontabWrite, linuxCrontabRemove = origList, origWrite, origRemove
	})
	home := t.TempDir()
	executablePath = func() (string, error) { return "/tmp/oct-under-test", nil }
	homeDirPath = func() (string, error) { return home, nil }

	current := content
	linuxCrontabList = func() ([]byte, error) { return []byte(current), nil }
	linuxCrontabWrite = func(next string) error {
		current = next
		return nil
	}
	linuxCrontabRemove = func() error {
		current = ""
		return nil
	}
	return &current
}

func TestLinuxCommentedEntryIsNotEnabled(t *testing.T) {
	const job = "0 9 * * * '/oct' agent-update # oct-managed:agent-update\n"
	for name, content := range map[string]string{
		"hash":            "#" + job,
		"hash space":      "# " + job,
		"indented hash":   " \t# " + job,
		"among user rows": "MAILTO=a@b\n#" + job + "0 1 * * * /bin/true\n",
	} {
		t.Run(name, func(t *testing.T) {
			stubCrontab(t, content)
			l := &Linux{}
			status, err := l.Status(AgentUpdateTask)
			if err != nil || status != "disabled" {
				t.Errorf("Status() = %q, %v; want disabled", status, err)
			}
			state, err := l.Describe(AgentUpdateTask)
			if err != nil || state.Enabled {
				t.Errorf("Describe() = %+v, %v; want disabled", state, err)
			}
		})
	}
}

func TestLinuxDescribeSkipsCommentedCopyAboveActiveEntry(t *testing.T) {
	stubCrontab(t, "# 0 3 * * * '/oct' agent-update # oct-managed:agent-update\n"+
		"0 * * * * '/oct' agent-update # oct-managed:agent-update\n")
	state, err := (&Linux{}).Describe(AgentUpdateTask)
	if err != nil || !state.Enabled || state.Interval != OneHourInterval {
		t.Fatalf("Describe() = %+v, %v; want enabled 1h", state, err)
	}
}

func TestLinuxRewritePreservesUnrelatedLinesByteForByte(t *testing.T) {
	const before = "\n# my jobs\n\nMAILTO=a@b\n0 1 * * * /bin/true\n\n\n# tail comment\n"
	const after = "   \n0 2 * * * /bin/false\n\n"
	const old = "0 5 * * * '/oct' agent-update # oct-managed:agent-update\n"

	t.Run("enable", func(t *testing.T) {
		written := stubCrontab(t, before+old+after)
		if err := (&Linux{}).Enable(SessionRefreshTask, DailyInterval, 3); err != nil {
			t.Fatal(err)
		}
		if err := (&Linux{}).Disable(SessionRefreshTask); err != nil {
			t.Fatal(err)
		}
		if *written != before+old+after {
			t.Fatalf("enable+disable changed the crontab:\n got %q\nwant %q", *written, before+old+after)
		}
	})
	t.Run("disable", func(t *testing.T) {
		written := stubCrontab(t, before+old+after)
		if err := (&Linux{}).Disable(AgentUpdateTask); err != nil {
			t.Fatal(err)
		}
		if *written != before+after {
			t.Fatalf("got %q\nwant %q", *written, before+after)
		}
	})
}

func TestLinuxEnableOnEmptyOrUnterminatedCrontab(t *testing.T) {
	for name, tc := range map[string]struct{ content, prefix string }{
		"empty":        {"", ""},
		"unterminated": {"0 1 * * * /bin/true", "0 1 * * * /bin/true\n"},
	} {
		t.Run(name, func(t *testing.T) {
			written := stubCrontab(t, tc.content)
			if err := (&Linux{}).Enable(AgentUpdateTask, DailyInterval, 3); err != nil {
				t.Fatal(err)
			}
			entry, ok := findCrontabEntry(*written, AgentUpdateTask)
			if !ok || *written != tc.prefix+entry+"\n" {
				t.Fatalf("written = %q", *written)
			}
		})
	}
}
