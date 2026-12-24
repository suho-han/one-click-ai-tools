package cmd

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/ui"
	"github.com/suho-han/one-click-ai-tools/internal/usage"
	"golang.org/x/term"
)

// monitorIsTTY reports whether stdout is an interactive terminal; swap in
// tests. Non-TTY runs (pipes, cron, `--once | tee`) get plain output.
var monitorIsTTY = func() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

var monitorCmd = &cobra.Command{
	Use:     "monitor",
	GroupID: "core",
	Short:   "📡 Always-on usage monitoring screen",
	Long: `Keep refreshing a live usage table for all enabled providers.

Runs until interrupted on a terminal. Piped or non-interactive stdout
(e.g. oct monitor --once | tee file) automatically switches to plain
one-shot text: no screen clearing and no control hints.`,
	Example: `  oct monitor                          live full-screen view (default 30s refresh)
  oct monitor --once                   one snapshot and exit
  oct monitor --compact --interval 10s compact columns, faster refresh
  oct monitor --once | tee usage.txt   piped runs print plain text`,
	RunE: func(cmd *cobra.Command, args []string) error {
		interval, _ := cmd.Flags().GetDuration("interval")
		statePath, _ := cmd.Flags().GetString("state-path")
		once, _ := cmd.Flags().GetBool("once")
		sortBy, _ := cmd.Flags().GetString("sort-by")
		desc, _ := cmd.Flags().GetBool("desc")
		top, _ := cmd.Flags().GetInt("top")
		compact, _ := cmd.Flags().GetBool("compact")

		if err := validateMonitorSortBy(sortBy); err != nil {
			return err
		}
		if interval <= 0 {
			interval = 30 * time.Second
		}
		interactive := monitorIsTTY()
		live := interactive && !once

		if statePath == "" {
			statePath = usage.DefaultSnapshotPath()
		}
		runOnce := func() error {
			results, err := usageFetcher(cmd.Context())
			now := time.Now()
			if err != nil {
				return fmt.Errorf("fetch usage: %w", err)
			}
			visible := results
			if strings.TrimSpace(sortBy) != "" {
				visible = sortMonitorResults(results, sortBy, desc)
			}
			if top > 0 && top < len(visible) {
				visible = visible[:top]
			}
			printMonitorScreen(visible, now, compact, interactive, live)
			if !usage.HistoryDisabledByEnv() {
				if err := usage.AppendHistory("", results, now); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "history write error: %v\n", err)
				}
			}
			if err := usage.SaveSnapshot(statePath, results, now); err != nil {
				return fmt.Errorf("snapshot write error: %w", err)
			}
			path := "snapshot: " + ui.SingleLine(statePath)
			if interactive {
				path = ansi.Hardwrap(path, ui.TerminalWidth(os.Stdout), true)
			}
			fmt.Println(path)
			if live {
				fmt.Println("Ctrl+C to stop")
			}
			return nil
		}

		if !live {
			return runOnce()
		}

		// A failed refresh should not terminate a live monitor.
		refresh := func() {
			if err := runOnce(); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "[%s] %v\n", time.Now().Format("2006-01-02 15:04:05"), err)
			}
		}
		refresh()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-cmd.Context().Done():
				return cmd.Context().Err()
			case <-ticker.C:
				refresh()
			}
		}
	},
}

func printMonitorScreen(results []usage.UsageResult, now time.Time, compact, interactive, live bool) {
	width := ui.TerminalWidth(os.Stdout)
	compact = compact || width <= 100
	narrow := width < 61
	if live {
		fmt.Print("\033[H\033[2J")
	}
	fmt.Printf("oct monitor  |  %s\n", now.Format("2006-01-02 15:04:05"))
	fmt.Println(strings.Repeat("-", width))
	switch {
	case narrow:
		fmt.Printf("%-14s %-8s %s\n", "provider", "sev", "status")
	case compact:
		fmt.Printf("%-14s %-8s %-8s %-8s %-8s %s\n", "provider", "5h", "7d", "1m", "sev", "status")
	default:
		fmt.Printf("%-14s %-8s %-8s %-8s %-8s %-10s %-10s %-8s %s\n", "provider", "5h", "7d", "1m", "sev", "remaining", "limit", "status", "message")
	}

	for _, r := range results {
		provider := ui.Cell(monitorProviderDisplayLabel(r.Provider), 14)
		sev := usageSeverity(r)
		status := ui.Cell(r.Status, 8)
		if interactive {
			provider = colorizeMonitorProvider(provider)
			sev = colorizeSeverityLabel(sev)
			status = colorizeMonitorStatus(status)
		}
		five := ui.Cell(bucketVal(r, "5h"), 8)
		seven := ui.Cell(bucketVal(r, "7d"), 8)
		month := ui.Cell(bucketVal(r, "1m"), 8)
		if narrow {
			fmt.Printf("%s %s %s\n", padANSI(provider, 14), padANSI(sev, 8), status)
			fmt.Printf("  5h %s  7d %s  1m %s\n", padANSI(five, 8), padANSI(seven, 8), month)
			continue
		}
		fmt.Printf("%s %s %s %s %s ", padANSI(provider, 14), padANSI(five, 8),
			padANSI(seven, 8), padANSI(month, 8), padANSI(sev, 8))
		if compact {
			fmt.Println(status)
			continue
		}
		u := r.Used
		if rem, ok := usageRemaining(r.Used, r.Unit); ok {
			u = rem
		}
		fmt.Printf("%s %s %s %s\n", padANSI(ui.Cell(u, 10), 10), padANSI(ui.Cell(r.Limit, 10), 10),
			padANSI(status, 8), ui.Cell(r.Message, monitorMessageWidth(width)))
	}
	fmt.Println()
}

func monitorMessageWidth(width int) int {
	// Eight columns and separators occupy 82 cells before the message.
	if width <= 100 {
		return 0
	}
	return width - 82
}

func padANSI(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

func colorizeMonitorProvider(provider string) string {
	p := strings.ToLower(provider)
	code := ""
	switch {
	case strings.Contains(p, "antigravity"), strings.Contains(p, "gemini"):
		code = "94"
	case strings.Contains(p, "claude"):
		code = "93"
	case strings.Contains(p, "commandcode"), strings.Contains(p, "command code"):
		code = "94"
	case strings.Contains(p, "codex"), strings.Contains(p, "openai"):
		code = "96"
	case strings.Contains(p, "copilot"), strings.Contains(p, "github"):
		code = "95"
	case strings.Contains(p, "cursor"):
		code = "94"
	case strings.Contains(p, "opencode"):
		code = "97"
	}
	if code == "" {
		return provider
	}
	return "\x1b[1;" + code + "m" + provider + "\x1b[0m"
}

func colorizeSeverityLabel(sev string) string {
	switch strings.ToUpper(strings.TrimSpace(sev)) {
	case "CRIT":
		return "\x1b[1;91mCRIT\x1b[0m"
	case "WARN":
		return "\x1b[1;93mWARN\x1b[0m"
	case "OK":
		return "\x1b[1;92mOK\x1b[0m"
	default:
		return "\x1b[1;90m" + sev + "\x1b[0m"
	}
}

func colorizeMonitorStatus(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	switch s {
	case "ok":
		return "\x1b[1;92mok\x1b[0m"
	case "warn":
		return "\x1b[1;93mwarn\x1b[0m"
	default:
		return "\x1b[1;91m" + status + "\x1b[0m"
	}
}

func monitorProviderDisplayLabel(provider string) string {
	if !monitorSupportsProviderIcons() {
		return provider
	}
	p := strings.ToLower(strings.TrimSpace(provider))
	switch {
	case strings.Contains(p, "antigravity"), strings.Contains(p, "gemini"):
		return "✨ " + provider
	case strings.Contains(p, "cursor"):
		return "▣ " + provider
	case strings.Contains(p, "opencode"):
		return "🧩 " + provider
	case strings.Contains(p, "commandcode"), strings.Contains(p, "command code"):
		return "⌘ " + provider
	default:
		return provider
	}
}

func monitorSupportsProviderIcons() bool {
	if isTruthyEnv(os.Getenv("OCT_NO_ICONS")) {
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

func isTruthyEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// usageSeverity delegates to the shared internal/usage classification so
// monitor rows and statusline renderers can never disagree on thresholds.
func usageSeverity(r usage.UsageResult) string {
	return usage.UsageSeverity(r)
}

// monitorSortKeys are the values --sort-by accepts, matched by sortMonitorResults.
var monitorSortKeys = []string{"provider", "used", "5h", "7d", "1m"}

func validateMonitorSortBy(sortBy string) error {
	k := strings.ToLower(strings.TrimSpace(sortBy))
	if k == "" || slices.Contains(monitorSortKeys, k) {
		return nil
	}
	return fmt.Errorf("invalid --sort-by value %q (accepted: %s)", sortBy, strings.Join(monitorSortKeys, ", "))
}

func sortMonitorResults(results []usage.UsageResult, sortBy string, desc bool) []usage.UsageResult {
	out := make([]usage.UsageResult, len(results))
	copy(out, results)
	k := strings.ToLower(strings.TrimSpace(sortBy))
	if k == "" {
		return out
	}
	getMetric := func(r usage.UsageResult, metric string) float64 {
		switch metric {
		case "used":
			if v, ok := strconvParseSafe(r.Used); ok {
				return v
			}
		case "5h", "7d", "1m":
			if raw, ok := r.Buckets[metric]; ok {
				if v, ok := strconvParseSafe(raw); ok {
					return v
				}
			}
		}
		return -1
	}
	sort.SliceStable(out, func(i, j int) bool {
		if desc {
			i, j = j, i
		}
		a, b := out[i], out[j]
		var less bool
		switch k {
		case "used", "5h", "7d", "1m":
			av := getMetric(a, k)
			bv := getMetric(b, k)
			if av == bv {
				less = strings.ToLower(a.Provider) < strings.ToLower(b.Provider)
			} else {
				less = av < bv
			}
		default:
			less = strings.ToLower(a.Provider) < strings.ToLower(b.Provider)
		}
		return less
	})
	return out
}

func usageRemaining(raw string, unit string) (string, bool) {
	if !strings.EqualFold(unit, "percent") {
		return "", false
	}
	return usage.RemainingFromUsedPercent(raw)
}

// bucketVal resolves a bucket's display value for oct monitor's fixed-width
// columns and the legacy menubar's provider line/details. It intentionally
// omits the "% left" label that usage.BucketValue adds for the card-style
// `oct usage` table -- these are narrow, column-aligned surfaces where an
// extra label would break alignment -- but applies the identical used ->
// remaining inversion so the underlying numbers never disagree with it.
func bucketVal(r usage.UsageResult, key string) string {
	v := "-"
	if x, ok := r.Buckets[key]; ok && x != "" {
		v = x
	}
	if rem, ok := usageRemaining(v, r.Unit); ok {
		v = rem
	}
	if strings.EqualFold(r.Unit, "percent") && v != "-" {
		v += "%"
	}
	return v
}

func strconvParse(s string) (float64, error) {
	s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	return strconv.ParseFloat(s, 64)
}

func strconvParseSafe(s string) (float64, bool) {
	v, err := strconvParse(s)
	if err != nil {
		return 0, false
	}
	return v, true
}

func init() {
	rootCmd.AddCommand(monitorCmd)
	monitorCmd.Flags().Duration("interval", 30*time.Second, "refresh interval")
	monitorCmd.Flags().String("state-path", "", "snapshot file path (default: ~/.oct/state/usage-latest.json)")
	monitorCmd.Flags().Bool("once", false, "run one cycle and exit")
	monitorCmd.Flags().String("sort-by", "", "sort key: provider|used|5h|7d|1m (default: preserve configured order)")
	monitorCmd.Flags().Bool("desc", false, "sort descending")
	monitorCmd.Flags().Int("top", 0, "show top N providers (0=all)")
	monitorCmd.Flags().Bool("compact", false, "compact monitor output")
}
