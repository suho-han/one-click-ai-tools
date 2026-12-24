//go:build unix

package sessionrefresh

import (
	"strings"
	"testing"
	"time"
)

func TestProbeCommandOutputLingeringGrandchildIsSuccess(t *testing.T) {
	start := time.Now()
	out, err := probeCommandOutput(t.Context(), 20*time.Second, "sh", "-c", "sleep 5 & echo Logged in")
	if err != nil || strings.TrimSpace(string(out)) != "Logged in" {
		t.Fatalf("got %q, %v, want the output and no error", out, err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("took %v, want the wait to end shortly after the child exits", elapsed)
	}
}
