package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/runlog"
)

// runlogTestHome enables run logging into a throwaway home.
func runlogTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	old := runLogEnabled
	t.Cleanup(func() { runLogEnabled = old })
	runLogEnabled = true
	return home
}

// A token cut at the size limit no longer matches its redaction pattern, so
// masking has to happen before truncation.
func TestRecordRunRedactsBeforeTruncating(t *testing.T) {
	home := runlogTestHome(t)
	// Puts the 2000-byte limit 10 characters past "sk-".
	filler := strings.Repeat("word ", 397) + "cut: " // 1990 bytes
	token := "sk-" + strings.Repeat("FAKE", 10)
	recordRun(nil, time.Now(), 1, errors.New(filler[3:]+token+strings.Repeat(" tail", 20)))

	data, err := os.ReadFile(runlog.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	var entry runlog.Entry
	if err := json.Unmarshal(bytes.TrimSpace(data), &entry); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(entry.Error, "sk-FAKE") {
		t.Fatalf("token prefix written to the log: %q", entry.Error[len(entry.Error)-40:])
	}
	if !strings.HasSuffix(entry.Error, "…") {
		t.Fatalf("error was not truncated: %d bytes", len(entry.Error))
	}
}

func TestRunCLIDoesNotRecordSubcommandHelp(t *testing.T) {
	home := runlogTestHome(t)
	// Cobra keeps flag values on the shared command tree between runs.
	t.Cleanup(func() {
		if f := usageCmd.Flags().Lookup("help"); f != nil {
			_ = f.Value.Set("false")
			f.Changed = false
		}
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	if code := runCLI([]string{"usage", "--help"}, io.Discard, io.Discard); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if data, err := os.ReadFile(runlog.Path(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("help run was recorded: %s (err %v)", data, err)
	}
}
