package syscmd

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func testShell(script string) (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd.exe", []string{"/C", script}
	}
	return "/bin/sh", []string{"-c", script}
}

func TestCombinedOutputReportsTimeout(t *testing.T) {
	original := timeout
	timeout = 150 * time.Millisecond
	t.Cleanup(func() { timeout = original })

	start := time.Now()
	// The background child inherits stdout; WaitDelay must stop Wait from
	// hanging on its pipe after the shell is killed.
	script := "sleep 3 & wait"
	if runtime.GOOS == "windows" {
		script = "ping -n 4 127.0.0.1 >nul"
	}
	shell, args := testShell(script)
	_, err := CombinedOutput(shell, args...)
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
	script := "printf ok"
	if runtime.GOOS == "windows" {
		script = "echo ok"
	}
	shell, args := testShell(script)
	out, err := Output(shell, args...)
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "ok" {
		t.Fatalf("output = %q, want ok", got)
	}
}
