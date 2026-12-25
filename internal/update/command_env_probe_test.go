//go:build !windows

package update

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestProbeOutputDoesNotWaitForDescendants(t *testing.T) {
	start := time.Now()
	out, err := probeOutput(exec.Command("sh", "-c", "sleep 30 & echo 1.2.3"))
	if err != nil || strings.TrimSpace(string(out)) != "1.2.3" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("waited %s for a background process", elapsed)
	}
}
