package cmd

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestUsageReconnect(t *testing.T) {
	for _, tc := range []struct {
		name      string
		args      []string
		tty       bool
		status    string
		wantCall  bool
		wantError bool
	}{
		{"explicit terminal", []string{"antigravity"}, true, "ok", true, false},
		{"auth failure", []string{"antigravity"}, true, "error", true, true},
		{"background refused", []string{"antigravity"}, false, "ok", false, true},
		{"other provider refused", []string{"claude"}, true, "ok", false, true},
		{"missing provider", nil, true, "ok", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldRun, oldTTY := reconnectAntigravityUsage, reconnectStdinIsTerminal
			t.Cleanup(func() { reconnectAntigravityUsage = oldRun; reconnectStdinIsTerminal = oldTTY })
			called := false
			reconnectStdinIsTerminal = func() bool { return tc.tty }
			reconnectAntigravityUsage = func(context.Context) usage.UsageResult {
				called = true
				return usage.UsageResult{Status: tc.status, Message: "auth failed"}
			}
			var output bytes.Buffer
			usageReconnectCmd.SetOut(&output)
			usageReconnectCmd.SetContext(t.Context())
			t.Cleanup(func() { usageReconnectCmd.SetOut(nil); usageReconnectCmd.SetContext(nil) })
			err := usageReconnectCmd.Args(usageReconnectCmd, tc.args)
			if err == nil {
				err = usageReconnectCmd.RunE(usageReconnectCmd, tc.args)
			}
			if (err != nil) != tc.wantError || called != tc.wantCall {
				t.Fatalf("error=%v called=%v", err, called)
			}
			if !tc.wantError && !strings.Contains(output.String(), "cache refreshed") {
				t.Fatal(output.String())
			}
		})
	}
}

func TestUsageReconnectRejectsNonTerminalCharacterDevice(t *testing.T) {
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	previous := os.Stdin
	os.Stdin = input
	t.Cleanup(func() { os.Stdin = previous })
	if reconnectStdinIsTerminal() {
		t.Fatal("non-terminal character device accepted as an interactive terminal")
	}
}
