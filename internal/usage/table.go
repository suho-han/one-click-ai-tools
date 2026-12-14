package usage

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/suho-han/one-click-ai-tools/internal/ui"
)

func PrintTable(results []UsageResult) {
	RenderTable(os.Stdout, results)
}

func RenderTable(w io.Writer, results []UsageResult) {
	RenderTableWithTrends(w, results, nil, time.Time{})
}

// PrintTableWithTrends renders cards with an ETA row (trends[i] for results[i]).
func PrintTableWithTrends(results []UsageResult, trends []*HistoryTrend, now time.Time) {
	RenderTableWithTrends(os.Stdout, results, trends, now)
}

// RenderTableWithTrends adds an ETA row to each card when trends is non-nil.
func RenderTableWithTrends(w io.Writer, results []UsageResult, trends []*HistoryTrend, now time.Time) {
	width := ui.TerminalWidth(w)

	cardWidth := tableCardWidth(width)
	for i, r := range results {
		if i > 0 {
			fmt.Fprintln(w)
		}
		eta := ""
		if trends != nil || !now.IsZero() {
			var t *HistoryTrend
			if i < len(trends) {
				t = trends[i]
			}
			eta = formatETA(t, now)
		}
		renderProviderCard(w, r, cardWidth, eta)
	}
}

func colorizeProvider(label string, provider string) string {
	entry, ok := matchProvider(provider)
	if !ok || entry.ColorCode == "" {
		return label
	}
	return "\x1b[1;" + entry.ColorCode + "m" + label + "\x1b[0m"
}

func colorizeStatus(label string, status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "ok":
		return "\x1b[1;92m" + label + "\x1b[0m"
	case "warn":
		return "\x1b[1;93m" + label + "\x1b[0m"
	default:
		return "\x1b[1;91m" + label + "\x1b[0m"
	}
}

func colorizeMessage(message string, status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "warn":
		return "\x1b[93m" + message + "\x1b[0m"
	case "error":
		return "\x1b[91m" + message + "\x1b[0m"
	default:
		return message
	}
}

func providerDisplayLabel(provider string) string {
	if !supportsProviderIcons() {
		return provider
	}
	if entry, ok := matchProvider(provider); ok && entry.Label != "" {
		return entry.Label + provider
	}
	return provider
}

func supportsProviderIcons() bool {
	if isTruthy(os.Getenv("OCT_NO_ICONS")) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	if os.Getenv("WT_SESSION") != "" {
		return true
	}
	locale := strings.ToUpper(strings.TrimSpace(os.Getenv("LC_ALL")))
	if locale == "" {
		locale = strings.ToUpper(strings.TrimSpace(os.Getenv("LC_CTYPE")))
	}
	if locale == "" {
		locale = strings.ToUpper(strings.TrimSpace(os.Getenv("LANG")))
	}
	return strings.Contains(locale, "UTF-8") || strings.Contains(locale, "UTF8")
}

func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func tableMessageWidth(width int) int {
	switch {
	case width <= 80:
		return 10
	case width <= 100:
		return 20
	case width <= 120:
		return 28
	default:
		return 40
	}
}

func truncateText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 3 {
		return truncateAtRuneBoundary(s, max)
	}
	return truncateAtRuneBoundary(s, max-3) + "..."
}

// truncateAtRuneBoundary cuts s to at most max bytes without splitting a
// multi-byte rune.
func truncateAtRuneBoundary(s string, max int) string {
	if max >= len(s) {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

func tableCardWidth(width int) int {
	switch {
	case width < 40:
		return 40
	case width > 92:
		return 92
	default:
		return width
	}
}

func renderProviderCard(w io.Writer, r UsageResult, cardWidth int, eta string) {
	innerWidth := cardWidth - 2
	providerLabel := providerDisplayLabel(r.Provider)
	statusLabel := strings.ToUpper(strings.TrimSpace(r.Status))
	if statusLabel == "" {
		statusLabel = "UNKNOWN"
	}

	fmt.Fprintf(w, "╭%s╮\n", strings.Repeat("─", innerWidth))
	fmt.Fprintln(w, cardTitleLine(providerLabel, r.Provider, statusLabel, r.Status, innerWidth))
	fmt.Fprintf(w, "├%s┤\n", strings.Repeat("─", innerWidth))
	fmt.Fprintln(w, cardKeyValueLine("Plan", tablePlanLabel(r.Plan), innerWidth, ""))
	for i, line := range usageSummaryLines(r) {
		key := ""
		if i == 0 {
			key = "Quota"
		}
		// Keep every quota window visible even when the combined line
		// does not fit a narrow card.
		if ansi.StringWidth(line) > innerWidth-10 {
			for _, part := range strings.Split(line, " · ") {
				fmt.Fprintln(w, cardKeyValueLine(key, part, innerWidth, ""))
				key = ""
			}
		} else {
			fmt.Fprintln(w, cardKeyValueLine(key, line, innerWidth, ""))
		}
	}
	if eta != "" {
		fmt.Fprintln(w, cardKeyValueLine("ETA", eta, innerWidth, ""))
	}
	fmt.Fprintln(w, cardKeyValueLine("Source", tableSourceLabel(r.Source), innerWidth, ""))
	if msg := ui.SingleLine(r.Message); msg != "" {
		// Give short messages a second line on narrow screens while
		// keeping verbose provider errors bounded.
		first, rest, _ := strings.Cut(ansi.Wrap(msg, innerWidth-10, ""), "\n")
		fmt.Fprintln(w, cardKeyValueLine("Note", first, innerWidth, r.Status))
		if rest != "" {
			fmt.Fprintln(w, cardKeyValueLine("", rest, innerWidth, r.Status))
		}
	}
	fmt.Fprintf(w, "╰%s╯\n", strings.Repeat("─", innerWidth))
}

func cardTitleLine(providerLabel, provider, statusLabel, status string, innerWidth int) string {
	right := ui.Cell(statusLabel, innerWidth/2) + " "
	left := " " + ui.Cell(providerLabel, innerWidth-ansi.StringWidth(right)-2)
	gap := innerWidth - ansi.StringWidth(left) - ansi.StringWidth(right)
	return "│" +
		colorizeProvider(left, provider) +
		strings.Repeat(" ", gap) +
		colorizeStatus(right, status) +
		"│"
}

func cardKeyValueLine(key, value string, innerWidth int, statusForValue string) string {
	keyLabel := fmt.Sprintf(" %-7s", key)
	maxValueWidth := innerWidth - ansi.StringWidth(keyLabel) - 2
	value = ui.Cell(value, maxValueWidth)
	if value == "" {
		value = "—"
	}
	padding := maxValueWidth + 1 - ansi.StringWidth(value)
	if statusForValue != "" {
		value = colorizeMessage(value, statusForValue)
	}
	return "│" + keyLabel + " " + value + strings.Repeat(" ", padding) + "│"
}

func tableSourceLabel(source string) string {
	source = strings.TrimSpace(source)
	if source == "" {
		return "—"
	}
	return source
}
