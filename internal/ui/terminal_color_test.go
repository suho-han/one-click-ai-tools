package ui

import "testing"

func TestPaintLeavesTextPlainWithoutTerminal(t *testing.T) {
	// go test captures stdout, so it is not a terminal here.
	if got := Paint("91", "text"); got != "text" {
		t.Fatalf("got %q", got)
	}
}
