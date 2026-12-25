package cmd

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/telemetry"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

// argsCheckPositional is every command that takes positional arguments, with
// one argument list it must accept. A new command that takes arguments has to
// be listed here and declare its own Args validator.
var argsCheckPositional = map[string][]string{
	"oct alert config set":                    {"k", "v"},
	"oct alert config set-provider-threshold": {"5h", "80"},
	"oct completion":                          {"zsh"},
	"oct config account add":                  {"codex", "work"},
	"oct config account remove":               {"codex", "work"},
	"oct config credential remove":            {"p"},
	"oct config credential set":               {"p"},
	"oct config credential test":              {"p"},
	"oct config set menubar-title-mode":       {"oct"},
	"oct config set telemetry-enabled":        {"true"},
	"oct config set tools":                    {"codex"},
	"oct feedback":                            {"two", "words"},
	"oct help":                                {"config", "set"},
	"oct menubar reconnect":                   {"codex"},
	"oct statusline config":                   {"zsh"},
	"oct statusline install":                  {"zsh"},
	"oct usage reconnect":                     {"antigravity"},
}

// argsCheckGroups are the parents that have no action of their own.
var argsCheckGroups = []string{
	"alert config",
	"alert snooze",
	"config account",
	"config credential",
	"config set",
	"doctor",
}

func argsCheckWalk(c *cobra.Command, visit func(*cobra.Command)) {
	visit(c)
	for _, child := range c.Commands() {
		argsCheckWalk(child, visit)
	}
}

// Only Args validators are called here, never a command's Run functions.
func TestArgsValidationRejectsStrayArguments(t *testing.T) {
	installArgsValidation()
	seen := map[string]bool{}
	argsCheckWalk(rootCmd, func(c *cobra.Command) {
		path := c.CommandPath()
		if c == rootCmd || strings.HasPrefix(c.Name(), "__") {
			return
		}
		if valid, ok := argsCheckPositional[path]; ok {
			seen[path] = true
			if c.Args == nil {
				t.Errorf("%s: takes arguments but has no Args validator", path)
			} else if err := c.ValidateArgs(valid); err != nil {
				t.Errorf("%s %v: %v", path, valid, err)
			}
			return
		}
		if err := c.ValidateArgs([]string{"zzbogus"}); err == nil {
			t.Errorf("%s: accepted a stray argument", path)
		} else if !strings.Contains(err.Error(), `unknown command "zzbogus" for "`+path+`"`) {
			t.Errorf("%s: error = %v", path, err)
		}
		if err := c.ValidateArgs(nil); err != nil {
			t.Errorf("%s: rejected no arguments: %v", path, err)
		}
	})
	for path := range argsCheckPositional {
		if !seen[path] {
			t.Errorf("%s: listed command not found", path)
		}
	}
}

func TestArgsValidationKeepsRootUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"zzbogus"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), `oct: unknown command "zzbogus" for "oct"`) {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestArgsValidationGroupCommands(t *testing.T) {
	installArgsValidation()
	for _, group := range argsCheckGroups {
		t.Run(group, func(t *testing.T) {
			viperResetForTest(t)
			args := strings.Fields(group)
			target, rest, err := rootCmd.Find(args)
			if err != nil || len(rest) != 0 {
				t.Fatalf("find: %v %v", rest, err)
			}
			// runCLI is only safe while the parent has no action of its own.
			if target.Runnable() && !isHelpOnlyCommand(target) {
				t.Fatalf("%s has a real action", group)
			}
			cfg := writeTempConfig(t)
			run := func(extra ...string) (int, string, string) {
				var stdout, stderr bytes.Buffer
				all := append([]string{"--config", cfg}, args...)
				code := runCLI(append(all, extra...), &stdout, &stderr)
				return code, stdout.String(), stderr.String()
			}

			code, stdout, stderr := run("zzbogus")
			want := `oct: unknown command "zzbogus" for "oct ` + group + `"`
			if code != 1 || !strings.Contains(stderr, want) || stdout != "" {
				t.Errorf("unknown subcommand: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}

			code, stdout, stderr = run()
			if code != 0 || stderr != "" || !strings.Contains(stdout, "Usage:\n  oct "+group+" [command]") {
				t.Errorf("bare parent: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestArgsValidationSuggestsSubcommand(t *testing.T) {
	installArgsValidation()
	target, _, err := rootCmd.Find([]string{"menubar"})
	if err != nil {
		t.Fatal(err)
	}
	err = target.ValidateArgs([]string{"stpo"})
	if err == nil || !strings.Contains(err.Error(), "Did you mean this?\n\tstop") {
		t.Fatalf("err = %v", err)
	}
}

func TestMonitorRejectsUnknownSortByBeforeFetch(t *testing.T) {
	oldTTY, oldFetch := monitorIsTTY, usageFetcher
	t.Cleanup(func() {
		monitorIsTTY, usageFetcher = oldTTY, oldFetch
		for name, value := range map[string]string{"sort-by": "", "once": "false"} {
			flag := monitorCmd.Flags().Lookup(name)
			_ = flag.Value.Set(value)
			flag.Changed = false
		}
	})
	monitorIsTTY = func() bool { return false }
	fetched := false
	usageFetcher = func(context.Context) ([]usage.UsageResult, error) {
		fetched = true
		return nil, errors.New("stubbed fetch")
	}
	viperResetForTest(t)
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"--config", writeTempConfig(t), "monitor", "--once", "--sort-by", "nope"}, &stdout, &stderr)
	want := `oct: invalid --sort-by value "nope" (accepted: provider, used, 5h, 7d, 1m)`
	if fetched || code != 1 || !strings.Contains(stderr.String(), want) {
		t.Fatalf("fetched=%v code=%d stderr=%q", fetched, code, stderr.String())
	}
}

// Making a parent runnable must not change its help.
func TestArgsValidationGroupHelpUnchanged(t *testing.T) {
	installArgsValidation()
	for _, group := range argsCheckGroups {
		target, _, err := rootCmd.Find(strings.Fields(group))
		if err != nil || !isHelpOnlyCommand(target) {
			t.Fatalf("%s: not marked help-only (%v)", group, err)
		}
		if usage := target.UsageString(); strings.Contains(usage, target.UseLine()+"\n") {
			t.Errorf("%s: usage gained a line:\n%s", group, usage)
		}
		for _, child := range target.Commands() {
			if usage := child.UsageString(); !strings.Contains(usage, child.UseLine()) {
				t.Errorf("%s: usage line missing:\n%s", child.CommandPath(), usage)
			}
		}
	}
}

func TestArgsValidationBareGroupSendsNoTelemetry(t *testing.T) {
	viperResetForTest(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CI", "false")
	t.Setenv("DO_NOT_TRACK", "")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	previous := telemetry.Endpoint
	telemetry.Endpoint = server.URL + "/v1/events"
	t.Cleanup(func() { telemetry.Endpoint = previous })

	cfg := writeTempConfig(t)
	run := func(args ...string) {
		var stdout, stderr bytes.Buffer
		if code := runCLI(append([]string{"--config", cfg}, args...), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
	}
	// Positive control: an ordinary command does reach this server.
	run("alert", "config", "show")
	before := requests.Load()
	if before == 0 {
		t.Fatal("control command sent no events")
	}
	run("doctor")
	if n := requests.Load() - before; n != 0 {
		t.Fatalf("bare parent sent %d events", n)
	}
}
