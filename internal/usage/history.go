package usage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
)

const (
	historyMaxAge   = 30 * 24 * time.Hour
	historyMaxLines = 20000
	// historyRepeatInterval is how often an unchanged reading is recorded.
	historyRepeatInterval = 5 * time.Minute
	historyLockTimeout    = 2 * time.Second
	trendWindow           = 6 * time.Hour
	activityWindow        = 24 * time.Hour
	// activityResetDrop is the drop in percentage points above which a lower
	// reading is a window reset rather than jitter.
	activityResetDrop = 1.0
)

// HistorySample is one JSONL line: one (provider, window) reading.
type HistorySample struct {
	TS       string  `json:"ts"`
	Provider string  `json:"provider"`
	Window   string  `json:"window"`
	Unit     string  `json:"unit"`
	Used     float64 `json:"used"`
	Limit    float64 `json:"limit"`
}

// HistoryTrend is the per-result forecast exposed as the JSON "history" object.
type HistoryTrend struct {
	BurnRatePerHour float64 `json:"burn_rate_per_hour"`
	EtaAt           string  `json:"eta_at,omitempty"`
	Samples         int     `json:"samples"`
	// Activity24h is the percentage points the weekly window rose over the
	// last 24h (see ComputeActivity).
	Activity24h float64 `json:"activity_24h"`
}

func DefaultHistoryPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".oct", "state", "usage-history.jsonl")
}

// HistoryDisabledByEnv reports OCT_USAGE_HISTORY=0 (or false/off/no).
func HistoryDisabledByEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("OCT_USAGE_HISTORY"))) {
	case "0", "false", "off", "no":
		return true
	}
	return false
}

// samplesFromResults extracts recordable percent samples from live results.
func samplesFromResults(results []UsageResult, now time.Time) []HistorySample {
	ts := now.UTC().Format(time.RFC3339)
	var out []HistorySample
	for _, r := range results {
		if !strings.EqualFold(strings.TrimSpace(r.Unit), "percent") {
			// A count unit still carries a used percentage in "quota" (Copilot).
			if used, ok := ParsePercent(r.Buckets["quota"]); ok {
				out = append(out, HistorySample{TS: ts, Provider: r.Provider, Window: "quota", Unit: "percent", Used: used, Limit: 100})
			}
			continue
		}
		if used, ok := ParsePercent(r.Used); ok {
			limit := 100.0
			if l := strings.TrimSpace(r.Limit); l != "" {
				if v, ok := ParsePercent(l); ok {
					limit = v
				}
			}
			out = append(out, HistorySample{TS: ts, Provider: r.Provider, Window: "", Unit: "percent", Used: used, Limit: limit})
		}
		for w, v := range r.Buckets {
			if used, ok := ParsePercent(v); ok {
				out = append(out, HistorySample{TS: ts, Provider: r.Provider, Window: w, Unit: "percent", Used: used, Limit: 100})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].Window < out[j].Window
	})
	return out
}

// LoadHistory reads the history file, skipping unparseable lines.
func LoadHistory(path string) ([]HistorySample, error) {
	if path == "" {
		path = DefaultHistoryPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []HistorySample
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var s HistorySample
		if json.Unmarshal(line, &s) != nil || s.Provider == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, s.TS); err != nil {
			continue
		}
		out = append(out, s)
	}
	return out, sc.Err()
}

// AppendHistory records the live results and then enforces retention
// (30 days, 20000 lines). Appends use O_APPEND; truncation swaps a temp file.
func AppendHistory(path string, results []UsageResult, now time.Time) error {
	if path == "" {
		path = DefaultHistoryPath()
	}
	samples := samplesFromResults(results, now)
	if len(samples) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	// The lock keeps another oct process's samples from being lost when this
	// one replaces the file.
	ctx, cancel := context.WithTimeout(context.Background(), historyLockTimeout)
	defer cancel()
	unlock, err := lockFile(ctx, path+".lock")
	if err != nil {
		return err
	}
	defer unlock()
	recorded, err := LoadHistory(path)
	if err != nil {
		return err
	}
	if samples = newHistorySamples(recorded, samples, now); len(samples) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, s := range samples {
		b, err := json.Marshal(s)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, werr := f.Write(buf.Bytes())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	return pruneHistory(path, now)
}

// newHistorySamples drops readings that repeat a recent one, so that frequent
// refreshes do not push the last 24 hours out of the line limit.
func newHistorySamples(recorded, samples []HistorySample, now time.Time) []HistorySample {
	type key struct{ provider, window string }
	last := make(map[key]HistorySample, len(samples))
	for _, s := range recorded {
		last[key{s.Provider, s.Window}] = s
	}
	return slices.DeleteFunc(samples, func(s HistorySample) bool {
		prev, ok := last[key{s.Provider, s.Window}]
		if !ok || prev.Used != s.Used {
			return false
		}
		at, err := time.Parse(time.RFC3339, prev.TS)
		return err == nil && !at.After(now) && now.Sub(at) < historyRepeatInterval
	})
}

func pruneHistory(path string, now time.Time) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cutoff := now.Add(-historyMaxAge)
	var kept [][]byte
	dropped := false
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var s HistorySample
		if json.Unmarshal(line, &s) != nil {
			dropped = true
			continue
		}
		t, err := time.Parse(time.RFC3339, s.TS)
		if err != nil || t.Before(cutoff) {
			dropped = true
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) > historyMaxLines {
		kept = kept[len(kept)-historyMaxLines:]
		dropped = true
	}
	if !dropped {
		return nil
	}
	out := bytes.Join(kept, []byte{'\n'})
	if len(kept) > 0 {
		out = append(out, '\n')
	}
	return fsutil.WriteFileAtomic(path, out, 0600)
}

// ComputeBurn derives the burn rate and exhaustion ETA for one
// (provider, window) from samples. resetAt may be zero. Returns nil when no
// forecast is possible (fewer than 2 samples in the last 6h after discarding
// segments before a usage reset).
func ComputeBurn(samples []HistorySample, provider, window string, now, resetAt time.Time) *HistoryTrend {
	type pt struct {
		t time.Time
		u float64
	}
	var pts []pt
	for _, s := range samples {
		if s.Provider != provider || s.Window != window {
			continue
		}
		t, err := time.Parse(time.RFC3339, s.TS)
		if err != nil || t.Before(now.Add(-trendWindow)) || t.After(now) {
			continue
		}
		pts = append(pts, pt{t, s.Used})
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].t.Before(pts[j].t) })
	// Decreasing usage means a reset/window switch: keep only what follows it.
	start := 0
	for i := 1; i < len(pts); i++ {
		if pts[i].u < pts[i-1].u {
			start = i
		}
	}
	pts = pts[start:]
	if len(pts) < 2 {
		return nil
	}
	first, last := pts[0], pts[len(pts)-1]
	hours := last.t.Sub(first.t).Hours()
	if hours <= 0 {
		return nil
	}
	rate := (last.u - first.u) / hours
	trend := &HistoryTrend{BurnRatePerHour: rate, Samples: len(pts)}
	remaining := 100 - last.u
	if rate <= 0 || remaining <= 0 {
		return trend
	}
	eta := now.Add(time.Duration(remaining / rate * float64(time.Hour)))
	if !resetAt.IsZero() && eta.After(resetAt) {
		return trend // window resets before exhaustion: no ETA
	}
	trend.EtaAt = eta.UTC().Format(time.RFC3339)
	return trend
}

// ComputeActivity returns the percentage points the provider's weekly window
// rose over the last 24h, summed across resets. It reads the "7d" window, else
// the busiest "* 7d" window, else the busiest named window.
func ComputeActivity(samples []HistorySample, provider string, now time.Time) float64 {
	type pt struct {
		t time.Time
		w string
		u float64
	}
	var pts []pt
	for _, s := range samples {
		// Window "" switches between underlying windows, so it is never used.
		if s.Provider != provider || s.Window == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, s.TS)
		if err != nil || t.Before(now.Add(-activityWindow)) || t.After(now) {
			continue
		}
		pts = append(pts, pt{t, s.Window, s.Used})
	}
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].t.Before(pts[j].t) })

	peak := map[string]float64{}
	rise := map[string]float64{}
	for _, p := range pts {
		high, seen := peak[p.w]
		switch {
		case !seen || high-p.u > activityResetDrop:
			peak[p.w] = p.u
		case p.u > high:
			rise[p.w] += p.u - high
			peak[p.w] = p.u
		}
	}

	busiest := func(match func(string) bool) (best float64, found bool) {
		for w := range peak {
			if match(w) {
				best, found = math.Max(best, rise[w]), true
			}
		}
		return best, found
	}
	v, found := busiest(func(w string) bool { return w == "7d" })
	if !found {
		v, found = busiest(func(w string) bool { return strings.HasSuffix(w, " 7d") })
	}
	if !found {
		v, _ = busiest(func(string) bool { return true })
	}
	return math.Round(v*10) / 10
}

// ComputeTrends returns one trend (or nil) per result, picking the window with
// the earliest ETA, else the highest burn rate. Without a burn trend, recent
// activity alone yields a trend with no forecast (zero samples).
func ComputeTrends(samples []HistorySample, results []UsageResult, now time.Time) []*HistoryTrend {
	out := make([]*HistoryTrend, len(results))
	for i, r := range results {
		windows := []string{""}
		for w := range r.Buckets {
			windows = append(windows, w)
		}
		sort.Strings(windows)
		var best *HistoryTrend
		for _, w := range windows {
			var resetAt time.Time
			if v, ok := r.BucketResets[w]; ok {
				resetAt, _ = parseBucketResetTime(v)
			}
			t := ComputeBurn(samples, r.Provider, w, now, resetAt)
			if t == nil {
				continue
			}
			if best == nil || trendBetter(t, best) {
				best = t
			}
		}
		activity := ComputeActivity(samples, r.Provider, now)
		if best != nil {
			best.Activity24h = activity
		} else if activity > 0 {
			best = &HistoryTrend{Activity24h: activity}
		}
		out[i] = best
	}
	return out
}

func trendBetter(a, b *HistoryTrend) bool {
	if (a.EtaAt != "") != (b.EtaAt != "") {
		return a.EtaAt != ""
	}
	if a.EtaAt != "" {
		return a.EtaAt < b.EtaAt
	}
	return a.BurnRatePerHour > b.BurnRatePerHour
}

// LoadTrends reads the default history and computes trends for results.
// Errors yield nil trends: a trend is never worth failing a usage report.
func LoadTrends(path string, results []UsageResult, now time.Time) []*HistoryTrend {
	samples, err := LoadHistory(path)
	if err != nil || len(samples) == 0 {
		return nil
	}
	return ComputeTrends(samples, results, now)
}

func formatETA(t *HistoryTrend, now time.Time) string {
	if t == nil || t.EtaAt == "" {
		return "-"
	}
	eta, err := time.Parse(time.RFC3339, t.EtaAt)
	if err != nil {
		return "-"
	}
	d := eta.Sub(now)
	if d < time.Minute {
		return "<1m"
	}
	return "~" + strconv.FormatFloat(d.Hours(), 'f', 1, 64) + "h (" + eta.Local().Format("15:04") + ")"
}
