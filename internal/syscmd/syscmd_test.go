package syscmd

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCombinedOutputReportsTimeout(t *testing.T) {
	original := timeout
	timeout = 150 * time.Millisecond
	t.Cleanup(func() { timeout = original })

	start := time.Now()
	name, args := "/bin/sh", []string{"-c", "sleep 3 & wait"}
	if runtime.GOOS == "windows" {
		// The POSIX test holds stdout open with a background child; on
		// Windows exercise the same deadline with the built-in ping delay.
		name, args = "ping", []string{"-n", "4", "127.0.0.1"}
	}
	_, err := CombinedOutput(name, args...)
	if err == nil {
		t.Fatal("CombinedOutput returned nil for a hung command")
	}
	if !strings.Contains(err.Error(), "timed out after") {
		t.Fatalf("error = %v, want timeout detail", err)
	}
	if elapsed := time.Since(start); elapsed > 2500*time.Millisecond {
		t.Fatalf("command took %s, timeout not enforced", elapsed)
	}
}

func TestOutputReturnsCapturedOutput(t *testing.T) {
	name, args, want := "/bin/sh", []string{"-c", "printf ok"}, "ok"
	if runtime.GOOS == "windows" {
		name, args, want = "cmd", []string{"/C", "echo ok"}, "ok"
	}
	out, err := Output(name, args...)
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
