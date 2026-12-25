package ui

import (
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

// ColorEnabled reports whether stdout should get ANSI colors: only on a
// terminal, and not when NO_COLOR is set or TERM is "dumb".
var ColorEnabled = func() bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && term.IsTerminal(int(os.Stdout.Fd()))
}

// Paint wraps text in the given SGR parameters when stdout takes color.
func Paint(sgr, text string) string {
	if !ColorEnabled() {
		return text
	}
	return "\x1b[" + sgr + "m" + text + "\x1b[0m"
}

// TerminalWidth re-reads the live width on each refresh. COLUMNS is often
// unset outside the shell, but is useful for redirected output.
func TerminalWidth(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if cols, _, err := term.GetSize(int(f.Fd())); err == nil && cols > 0 {
			return max(40, cols)
		}
	}
	if cols, err := strconv.Atoi(strings.TrimSpace(os.Getenv("COLUMNS"))); err == nil && cols >= 40 {
		return min(cols, 1000)
	}
	return 100
}

// Cell keeps provider data on one line. Apply terminal styling only after
// stripping embedded control sequences and fitting whole graphemes.
func Cell(text string, columns int) string {
	return ansi.Truncate(SingleLine(text), columns, "...")
}

// SingleLine removes terminal controls without limiting the display width.
func SingleLine(text string) string {
	plain := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, ansi.Strip(text))
	return strings.TrimSpace(plain)
}
