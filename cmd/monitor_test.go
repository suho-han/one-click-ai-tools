package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/ui"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
)

func TestSortMonitorResults(t *testing.T) {
	in := []usage.UsageResult{
		{Provider: "b", Unit: "percent", Used: "88", Buckets: map[string]string{"5h": "80"}},
		{Provider: "a", Unit: "percent", Used: "92", Buckets: map[string]string{"5h": "95"}},
	}
	out := sortMonitorResults(in, "used", true)
	if out[0].Provider != "a" {
		t.Fatalf("expected provider a first, got %s", out[0].Provider)
	}
}

func TestSortMonitorResults_EmptySortKeyPreservesInputOrder(t *testing.T) {
	in := []usage.UsageResult{
		{Provider: "codex"},
		{Provider: "claude-code"},
		{Provider: "antigravity"},
	}
	out := sortMonitorResults(in, "", false)
	for i := range in {
		if out[i].Provider != in[i].Provider {
			t.Fatalf("expected preserved order at %d: got %s want %s", i, out[i].Provider, in[i].Provider)
		}
	}
}

func TestUsageSeverity(t *testing.T) {
	if got := usageSeverity(usage.UsageResult{Unit: "percent", Used: "70"}); got != "OK" {
		t.Fatalf("expected OK, got %s", got)
	}
	if got := usageSeverity(usage.UsageResult{Unit: "percent", Used: "88"}); got != "WARN" {
		t.Fatalf("expected WARN, got %s", got)
	}
	if got := usageSeverity(usage.UsageResult{Unit: "percent", Used: "99"}); got != "CRIT" {
		t.Fatalf("expected CRIT, got %s", got)
	}
	if got := usageSeverity(usage.UsageResult{Unit: "percent", Used: "100", Status: "warn", Message: "No data: No local OpenCode session logs found"}); got != "WARN" {
		t.Fatalf("expected WARN for explicit warn status, got %s", got)
	}
}

func TestMonitorColorHelpers_DarkTerminalFriendly(t *testing.T) {
	origColor := ui.ColorEnabled
	t.Cleanup(func() { ui.ColorEnabled = origColor })
	ui.ColorEnabled = func() bool { return true }
	if got := colorizeSeverityLabel("CRIT"); got != "\x1b[1;91mCRIT\x1b[0m" {
		t.Fatalf("unexpected CRIT color label: %q", got)
	}
	if got := colorizeMonitorStatus("warn"); got != "\x1b[1;93mwarn\x1b[0m" {
		t.Fatalf("unexpected warn status label: %q", got)
	}
	if got := colorizeMonitorProvider("cursor"); got != "\x1b[1;94mcursor\x1b[0m" {
		t.Fatalf("expected updated cursor color label, got %q", got)
	}
	if got := colorizeMonitorProvider("claude"); got == "claude" {
		t.Fatalf("expected colored provider label, got %q", got)
	}
}

func TestMonitorWidthHelpers(t *testing.T) {
	if got := monitorMessageWidth(90); got != 0 {
		t.Fatalf("expected compact mode msg width 0 for narrow terminal, got %d", got)
	}
	if got := monitorMessageWidth(110); got != 28 {
		t.Fatalf("expected medium msg width 28, got %d", got)
	}
	if got := ui.Cell("abcdefghijklmnopqrstuvwxyz", 10); got != "abcdefg..." {
		t.Fatalf("unexpected cell truncation: %q", got)
	}
}

func TestPadANSI_VisibleWidth(t *testing.T) {
	colored := colorizeMonitorProvider("codex")
	padded := padANSI(colored, 14)
	if got := ansi.StringWidth(padded); got != 14 {
		t.Fatalf("expected visible width 14, got %d (%q)", got, padded)
	}
}

func TestMonitorProviderDisplayLabel_IconCapability(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if got := monitorProviderDisplayLabel("Cursor"); got != "▣ Cursor" {
		t.Fatalf("expected cursor icon label, got %q", got)
	}

	t.Setenv("TERM", "dumb")
	if got := monitorProviderDisplayLabel("OpenCode"); got != "OpenCode" {
		t.Fatalf("expected plain provider for dumb term, got %q", got)
	}
}

func TestMonitorProviderDisplayLabel_NoIconsEnv(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "1")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if got := monitorProviderDisplayLabel("Cursor"); got != "Cursor" {
		t.Fatalf("expected plain provider when OCT_NO_ICONS=1, got %q", got)
	}
}

func TestMonitorProviderDisplayLabel_NonUTF8Locale(t *testing.T) {
	t.Setenv("OCT_NO_ICONS", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "C")
	if got := monitorProviderDisplayLabel("OpenCode"); got != "OpenCode" {
		t.Fatalf("expected plain provider for non-utf8 locale, got %q", got)
	}
}

func TestSortMonitorResults_By5hAnd7d(t *testing.T) {
	in := []usage.UsageResult{
		{Provider: "gamma", Unit: "percent", Used: "10", Buckets: map[string]string{"5h": "20", "7d": "30"}},
		{Provider: "alpha", Unit: "percent", Used: "90", Buckets: map[string]string{"5h": "80", "7d": "40"}},
		{Provider: "beta", Unit: "percent", Used: "50", Buckets: map[string]string{"5h": "40", "7d": "95"}},
	}

	by5h := sortMonitorResults(in, "5h", true)
	if got := by5h[0].Provider; got != "alpha" {
		t.Fatalf("expected alpha first for --sort-by 5h --desc, got %s", got)
	}

	by7d := sortMonitorResults(in, "7d", true)
	if got := by7d[0].Provider; got != "beta" {
		t.Fatalf("expected beta first for --sort-by 7d --desc, got %s", got)
	}
}

func TestPrintMonitorScreen_AutoCompactOnNarrowWidth(t *testing.T) {
	t.Setenv("COLUMNS", "90")
	out := captureStdout(t, func() {
		printMonitorScreen([]usage.UsageResult{
			{Provider: "codex", Unit: "percent", Used: "88", Limit: "100", Status: "warn", Message: "high usage", Buckets: map[string]string{"5h": "88", "7d": "55"}},
		}, time.Now(), false, false, false)
	})

	if !strings.Contains(out, "provider") || !strings.Contains(out, "sev") {
		t.Fatalf("expected compact header columns in output, got: %q", out)
	}
	if strings.Contains(out, "message") {
		t.Fatalf("expected compact mode to omit message header, got: %q", out)
	}
}

func TestPrintMonitorScreen_TruncatesMessageByWidth(t *testing.T) {
	t.Setenv("COLUMNS", "110")
	longMsg := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	out := captureStdout(t, func() {
		printMonitorScreen([]usage.UsageResult{
			{Provider: "codex", Unit: "percent", Used: "88", Limit: "100", Status: "warn", Message: longMsg, Buckets: map[string]string{"5h": "88", "7d": "55"}},
		}, time.Now(), false, false, false)
	})

	if !strings.Contains(out, "message") {
		t.Fatalf("expected full header with message column, got: %q", out)
	}
	if !strings.Contains(out, "abcdefghijklmnopqrstuvwxy...") {
		t.Fatalf("expected message truncation for width 110, got: %q", out)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe create failed: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	fn()
	_ = w.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read captured stdout failed: %v", err)
	}
	return string(b)
}

func sampleMonitorResults() []usage.UsageResult {
	return []usage.UsageResult{
		{Provider: "codex", Unit: "percent", Used: "88", Limit: "100", Status: "warn", Message: "high usage", Buckets: map[string]string{"5h": "88", "7d": "55"}},
	}
}

// TestPrintMonitorScreenInteractiveVsPiped pins the TTY contract: piped
// output carries no escapes. Only the live view clears the screen.
func TestPrintMonitorScreenInteractiveVsPiped(t *testing.T) {
	t.Setenv("COLUMNS", "120")

	piped := captureStdout(t, func() {
		printMonitorScreen(sampleMonitorResults(), time.Now(), false, false, false)
	})
	if strings.Contains(piped, "\x1b") {
		t.Fatalf("piped output must not contain terminal escapes, got: %q", piped)
	}
	if strings.Contains(piped, "Ctrl+C to stop") {
		t.Fatalf("piped output must not print control hints, got: %q", piped)
	}
	if !strings.Contains(piped, "provider") {
		t.Fatalf("piped output still renders the table, got: %q", piped)
	}

	interactive := captureStdout(t, func() {
		printMonitorScreen(sampleMonitorResults(), time.Now(), false, true, true)
	})
	if !strings.Contains(interactive, "\x1b[H\x1b[2J") {
		t.Fatalf("interactive output should clear the screen, got: %q", interactive)
	}
}

func TestMonitorPipeKeepsFullSnapshotAndHistory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OCT_USAGE_HISTORY", "1")
	oldTTY, oldFetch := monitorIsTTY, usageFetcher
	t.Cleanup(func() { monitorIsTTY, usageFetcher = oldTTY, oldFetch })
	monitorIsTTY = func() bool { return false }
	calls := 0
	usageFetcher = func(context.Context) ([]usage.UsageResult, error) {
		calls++
		return []usage.UsageResult{{Provider: "first", Unit: "percent", Used: "10"}, {Provider: "second", Unit: "percent", Used: "90"}}, nil
	}
	cmd := &cobra.Command{}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	cmd.SetContext(ctx)
	path := filepath.Join(home, "custom.json")
	cmd.Flags().String("state-path", path, "")
	cmd.Flags().Int("top", 1, "")
	cmd.Flags().String("sort-by", "used", "")
	cmd.Flags().Bool("desc", true, "")
	var err error
	out := captureStdout(t, func() { err = monitorCmd.RunE(cmd, nil) })
	if err != nil || calls != 1 || strings.Contains(out, "first") || !strings.Contains(out, "second") {
		t.Fatalf("calls=%d err=%v output=%q", calls, err, out)
	}
	if !strings.Contains(out, "snapshot: "+path) || strings.Contains(out, "Ctrl+C") || strings.Contains(out, "\x1b") {
		t.Fatalf("invalid piped output: %q", out)
	}
	snap, err := usage.LoadSnapshot(path)
	if err != nil || len(snap.Results) != 2 || snap.Results[0].Provider != "first" {
		t.Fatalf("snapshot=%v err=%v", snap, err)
	}
	history, err := usage.LoadHistory("")
	if err != nil || len(history) != 2 {
		t.Fatalf("history=%v err=%v", history, err)
	}
}

func TestMonitorFitsTerminalCells(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("OCT_NO_ICONS", "")
	t.Setenv("TERM", "xterm")
	rows := []usage.UsageResult{
		{Provider: "Antigravity", Status: "ok", Unit: "percent", Buckets: map[string]string{"5h": "0.0"}},
		{Provider: "codex:개발팀", Status: "warn", Unit: "percent", Buckets: map[string]string{"5h": "0.0"}, Message: strings.Repeat("사용량 확인 ", 10)},
		{Provider: strings.Repeat("긴이름", 20), Status: "error", Used: strings.Repeat("9", 20), Message: "bad\n\x1b[2Jrow"},
	}
	for _, width := range []int{40, 60, 61, 80, 100, 101, 110, 121} {
		t.Setenv("COLUMNS", fmt.Sprint(width))
		out := captureStdout(t, func() { printMonitorScreen(rows, time.Now(), false, true, false) })
		if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "bad\n") {
			t.Fatalf("unexpected screen control at %d: %q", width, out)
		}
		for _, line := range strings.Split(ansi.Strip(out), "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatalf("%d: line overflows: %q", width, line)
			}
			if width >= 61 && strings.Contains(line, "100.0%") && ansi.StringWidth(strings.Split(line, "100.0%")[0]) != 15 {
				t.Fatalf("misaligned 5h: %q", line)
			}
		}
	}
}

func TestMonitorOneShotFailures(t *testing.T) {
	oldTTY, oldFetch := monitorIsTTY, usageFetcher
	t.Cleanup(func() { monitorIsTTY, usageFetcher = oldTTY, oldFetch })
	t.Setenv("OCT_USAGE_HISTORY", "0")
	cmd := &cobra.Command{}
	cmd.SetContext(t.Context())
	cmd.Flags().Bool("once", true, "")
	cmd.Flags().String("state-path", t.TempDir(), "")
	for _, tty := range []bool{true, false} {
		monitorIsTTY = func() bool { return tty }
		fetchErr := errors.New("unavailable")
		usageFetcher = func(context.Context) ([]usage.UsageResult, error) { return nil, fetchErr }
		if err := monitorCmd.RunE(cmd, nil); !errors.Is(err, fetchErr) {
			t.Fatalf("fetch error: %v", err)
		}
		usageFetcher = func(context.Context) ([]usage.UsageResult, error) { return sampleMonitorResults(), nil }
		var err error
		out := captureStdout(t, func() { err = monitorCmd.RunE(cmd, nil) })
		if err == nil || !strings.Contains(err.Error(), "snapshot write error") || strings.Contains(out, "snapshot:") || strings.Contains(out, "Ctrl+C") {
			t.Fatalf("snapshot error: %v output %q", err, out)
		}
	}
}

func TestMonitorDescendingStableTies(t *testing.T) {
	in := []usage.UsageResult{{Provider: "codex", Used: "2", Plan: "first"}, {Provider: "codex", Used: "2", Plan: "second"}}
	if got := sortMonitorResults(in, "used", true); got[0].Plan != "first" {
		t.Fatalf("ties reordered: %v", got)
	}
}
