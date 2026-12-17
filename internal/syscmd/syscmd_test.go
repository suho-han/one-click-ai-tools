package syscmd

import (
	"strings"
	"testing"
	"time"
)

func TestCombinedOutputReportsTimeout(t *testing.T) {
	original := timeout
	timeout = 150 * time.Millisecond
	t.Cleanup(func() { timeout = original })

	start := time.Now()
	// The background child inherits stdout; WaitDelay must stop Wait from
	// hanging on its pipe after the shell is killed.
	_, err := CombinedOutput("/bin/sh", "-c", "sleep 3 & wait")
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
	out, err := Output("/bin/sh", "-c", "printf ok")
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if string(out) != "ok" {
		t.Fatalf("output = %q, want ok", out)
	}
}
