//go:build unix

package execenv

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestCommandContextBoundsWaitAfterDeadline kills a shell whose background
// child still holds the output pipe: the deadline must end the wait.
func TestCommandContextBoundsWaitAfterDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	out, err := CommandContext(ctx, "sh", "-c", "sleep 5 & echo started; wait").CombinedOutput()
	if elapsed := time.Since(start); elapsed > 3500*time.Millisecond {
		t.Fatalf("CombinedOutput() took %v, want bounded by the 500ms deadline", elapsed)
	}
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("err = %v, ctx.Err() = %v, want a failure at the deadline", err, ctx.Err())
	}
	if strings.TrimSpace(string(out)) != "started" {
		t.Fatalf("output = %q, want the text printed before the kill", out)
	}
}

// TestCommandContextKeepsCleanExitSuccessful guards callers that run the
// returned Cmd directly and treat any error as failure: a lingering grandchild
// must not surface as exec.ErrWaitDelay.
func TestCommandContextKeepsCleanExitSuccessful(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	out, err := CommandContext(ctx, "sh", "-c", "sleep 2 & echo ok").Output()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("Output() = %q, %v, want ok and no error", out, err)
	}
}

func TestIgnoreWaitDelay(t *testing.T) {
	for script, wantOK := range map[string]bool{
		"sleep 3 & echo ok":         true,
		"sleep 3 & echo ok; exit 3": false,
	} {
		cmd := CommandContext(t.Context(), "sh", "-c", script)
		cmd.WaitDelay = 200 * time.Millisecond
		out, err := cmd.Output()
		if wantOK && !errors.Is(err, exec.ErrWaitDelay) {
			t.Fatalf("%q: err = %v, want exec.ErrWaitDelay before normalising", script, err)
		}
		if err = IgnoreWaitDelay(cmd, err); (err == nil) != wantOK {
			t.Fatalf("%q: IgnoreWaitDelay() = %v, want success %v", script, err, wantOK)
		}
		if strings.TrimSpace(string(out)) != "ok" {
			t.Fatalf("%q: output = %q, want ok", script, out)
		}
	}
}
