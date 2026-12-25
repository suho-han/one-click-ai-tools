//go:build unix

package usage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCommandOutputBoundsWaitAfterTimeout(t *testing.T) {
	for name, run := range map[string]func(context.Context, time.Duration, string, ...string) (string, error){
		"attached": commandOutput,
		"detached": commandOutputDetached,
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := run(t.Context(), 500*time.Millisecond, "sh", "-c", "sleep 5 & echo started; wait")
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("took %v, want bounded by the 500ms timeout", elapsed)
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("err = %v, want context.DeadlineExceeded", err)
			}
		})
	}
}

func TestCommandOutputLingeringGrandchildIsSuccess(t *testing.T) {
	for name, run := range map[string]func(context.Context, time.Duration, string, ...string) (string, error){
		"attached": commandOutput,
		"detached": commandOutputDetached,
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			out, err := run(t.Context(), 20*time.Second, "sh", "-c", "sleep 5 & echo token")
			if err != nil || out != "token" {
				t.Fatalf("got %q, %v, want token and no error", out, err)
			}
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("took %v, want the wait to end shortly after the child exits", elapsed)
			}
		})
	}
}

// TestDetachedCommandTimeoutKillsProcessTree checks that a timed-out detached
// command leaves no orphan behind.
func TestDetachedCommandTimeoutKillsProcessTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	_, err := commandOutputDetached(t.Context(), 500*time.Millisecond, "sh", "-c", "sleep 8 >/dev/null 2>&1 & echo $! > '"+pidFile+"'; wait")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	// init reaps the orphan shortly after the kill.
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	t.Fatalf("grandchild %d is still running after the command timed out", pid)
}
