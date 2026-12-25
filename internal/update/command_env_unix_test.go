//go:build unix

package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// installPaths covers both branches of runInstallWithFallback.
var installPaths = []struct {
	stub    string
	manager Manager
}{
	{"npm", Npm},
	{"cargo", Cargo},
}

func stubOnPATH(t *testing.T, name, script string) {
	t.Helper()
	binDir := t.TempDir()
	writeStubExecutable(t, filepath.Join(binDir, name), script)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func shortenInstallWaitDelay(t *testing.T) {
	t.Helper()
	orig := installWaitDelay
	installWaitDelay = 300 * time.Millisecond
	t.Cleanup(func() { installWaitDelay = orig })
}

func TestInstallBoundsWaitAfterDeadline(t *testing.T) {
	shortenInstallWaitDelay(t)
	for _, tc := range installPaths {
		t.Run(tc.stub, func(t *testing.T) {
			stubOnPATH(t, tc.stub, "sleep 5 &\necho started\nwait\n")
			ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
			defer cancel()

			start := time.Now()
			out, _, err := runInstallWithFallback(ctx, tc.manager, Tool{Package: "example"})
			if elapsed := time.Since(start); elapsed > 3500*time.Millisecond {
				t.Fatalf("install took %v, want bounded by the 500ms deadline", elapsed)
			}
			if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatalf("err = %v, ctx.Err() = %v, want a failure at the deadline", err, ctx.Err())
			}
			if !strings.Contains(string(out), "started") {
				t.Fatalf("output = %q, want the text printed before the kill", out)
			}
		})
	}
}

func TestInstallLingeringGrandchildIsSuccess(t *testing.T) {
	shortenInstallWaitDelay(t)
	for _, tc := range installPaths {
		t.Run(tc.stub, func(t *testing.T) {
			stubOnPATH(t, tc.stub, "sleep 5 &\necho installed\n")
			start := time.Now()
			out, _, err := runInstallWithFallback(t.Context(), tc.manager, Tool{Package: "example"})
			if err != nil || strings.TrimSpace(string(out)) != "installed" {
				t.Fatalf("got %q, %v, want installed and no error", out, err)
			}
			if elapsed := time.Since(start); elapsed > 3500*time.Millisecond {
				t.Fatalf("install took %v, want the wait to end after the child exits", elapsed)
			}
		})
	}
}

// TestVersionProbeWithGrandchild covers the probes that call Output directly:
// the deadline bounds a hung one, and a lingering helper process does not turn
// a printed version into "unknown".
func TestVersionProbeWithGrandchild(t *testing.T) {
	stubOnPATH(t, "oct-test-tool", "if [ -n \"$OCT_TEST_HANG\" ]; then sleep 5 & wait; fi\nsleep 2 &\necho 1.2.3\n")
	tool := Tool{BinaryName: "oct-test-tool"}
	if got := versionFromBinary(t.Context(), tool); got != "1.2.3" {
		t.Fatalf("versionFromBinary() = %q, want 1.2.3", got)
	}

	t.Setenv("OCT_TEST_HANG", "1")
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	if got := versionFromBinary(ctx, tool); got != "" {
		t.Fatalf("versionFromBinary() = %q for a hung probe, want empty", got)
	}
	if elapsed := time.Since(start); elapsed > 3500*time.Millisecond {
		t.Fatalf("versionFromBinary() took %v, want bounded by the 500ms deadline", elapsed)
	}
}
