package usage

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAntigravityReconnectAttachedIO(t *testing.T) {
	if os.Getenv("OCT_TEST_RECONNECT_IO") == "1" {
		fmt.Fprintln(os.Stderr, "synthetic login prompt")
		input := bufio.NewScanner(os.Stdin)
		if !input.Scan() || input.Text() != "synthetic input" {
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "synthetic quota result")
		os.Exit(0)
	}
	// Given a real subprocess that needs stdin and writes both output streams.
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input")
	if err := os.WriteFile(inputPath, []byte("synthetic input\n"), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	diagnostics, err := os.Create(filepath.Join(dir, "diagnostics"))
	if err != nil {
		t.Fatal(err)
	}
	defer diagnostics.Close()
	originalIn, originalErr := os.Stdin, os.Stderr
	os.Stdin, os.Stderr = input, diagnostics
	t.Cleanup(func() { os.Stdin, os.Stderr = originalIn, originalErr })
	t.Setenv("OCT_TEST_RECONNECT_IO", "1")
	// When the production adapter runs with attached input and tee'd output.
	output, err := antigravityReconnectOutput(t.Context(), 2*time.Minute, executable, "-test.run=^TestAntigravityReconnectAttachedIO$")
	if err != nil {
		t.Fatal(err)
	}
	// Then both diagnostics and quota output are captured and user-visible.
	visible, err := os.ReadFile(diagnostics.Name())
	if err != nil {
		t.Fatal(err)
	}
	if string(visible) != output || !strings.Contains(output, "synthetic login prompt") || !strings.Contains(output, "synthetic quota result") {
		t.Fatalf("reconnect did not tee both streams: %q / %q", output, visible)
	}
}
