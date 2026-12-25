package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Qwen Code usage. Qwen has no public quota API (the CLI itself learns about
// limits only from 429 responses), so oct reports a local estimate: it counts
// today's records in the CLI's token-usage JSONL logs
// (<QWEN_HOME|~/.qwen>/.../usage/token-usage-YYYY-MM.jsonl, one record per API
// call) against the qwen_daily_limit config (default 100, the post-2026-04
// OAuth free tier). The estimate covers this machine only.
const qwenUsageFilePattern = "token-usage-*.jsonl"

// qwenUsageDirDepth caps how deep under the Qwen home the walk descends, so a
// bloated session directory cannot turn into an unbounded scan.
const qwenUsageDirDepth = 4

// resolveQwenHome returns the Qwen Code data directory ($QWEN_HOME or
// ~/.qwen), matching the CLI's own resolution.
func resolveQwenHome() string {
	if home := os.Getenv("QWEN_HOME"); home != "" {
		return home
	}
	home, _ := userHomeDir()
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".qwen")
}

// describeQwenCredential reports the local-only estimation path: Qwen has no
// public quota API, so oct reads the CLI's token-usage JSONL logs and no
// secret is involved.
func describeQwenCredential() CredentialStatus {
	return describeQwenCredentialForHome("")
}

// describeQwenCredentialForHome probes one Qwen home directory; an explicit
// home (qwen:<name> account row) replaces $QWEN_HOME/~/.qwen.
func describeQwenCredentialForHome(home string) CredentialStatus {
	resolved := strings.TrimSpace(home)
	if resolved == "" {
		resolved = resolveQwenHome()
	}
	logsPresent := false
	if resolved != "" {
		if _, _, anyRecord := collectQwenUsage(resolved, time.Now()); anyRecord {
			logsPresent = true
		}
	}
	return CredentialStatus{
		Status: CredentialStatusInfo,
		Sources: []CredentialSource{{
			Kind:     CredentialKindLocal,
			Location: filepath.Join(resolved, "...", "usage", qwenUsageFilePattern),
			Found:    logsPresent,
			Note:     "token-usage JSONL logs; no API credential (plan label comes from record authType)",
		}},
		Note: "local estimate, this machine only",
	}
}

// qwenUsageRecord is the subset of a token-usage JSONL line oct reads. Field
// names other than apiDurationMs are read defensively: the CLI's design doc
// promises a local date, auth type, and token counters but only pins the
// duration key.
type qwenUsageRecord struct {
	Date      string          `json:"date"`
	LocalDate string          `json:"localDate"`
	AuthType  string          `json:"authType"`
	Model     string          `json:"model"`
	Timestamp json.RawMessage `json:"timestamp"`
}

// qwenTimestampString decodes the record's raw timestamp JSON (a number or a
// quoted string) to its plain value, so downstream parsers never see the JSON
// quotes.
func qwenTimestampString(rec qwenUsageRecord) string {
	raw := strings.TrimSpace(string(rec.Timestamp))
	if raw == "" {
		return ""
	}
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err == nil {
		return strings.TrimSpace(s)
	}
	return raw
}

// qwenRecordDate extracts the record's local date (YYYY-MM-DD), preferring the
// explicit date fields and falling back to a unix timestamp.
func qwenRecordDate(rec qwenUsageRecord) string {
	if d := strings.TrimSpace(rec.Date); d != "" {
		return d
	}
	if d := strings.TrimSpace(rec.LocalDate); d != "" {
		return d
	}
	s := qwenTimestampString(rec)
	if s == "" {
		return ""
	}
	if sec, err := strconv.ParseInt(s, 10, 64); err == nil {
		if sec > 10_000_000_000 { // milliseconds
			return time.UnixMilli(sec).Format("2006-01-02")
		}
		return time.Unix(sec, 0).Format("2006-01-02")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02")
	}
	return ""
}

// qwenPlanLabel turns a CLI auth type into a human plan label.
func qwenPlanLabel(authType string) string {
	t := strings.ToLower(authType)
	switch {
	case t == "":
		return ""
	case strings.Contains(t, "oauth"):
		return "OAuth"
	case strings.Contains(t, "key"):
		return "API Key"
	default:
		return authType
	}
}

// collectQwenUsage walks the Qwen home for token-usage JSONL files and returns
// (today's request count, plan label from the newest record, whether any
// records exist at all).
func collectQwenUsage(qwenHome string, now time.Time) (int, string, bool) {
	today := now.Format("2006-01-02")
	count := 0
	plan, planDate := "", ""
	anyRecord := false

	cache := qwenScanCache{}
	_ = readUsageScanCache(qwenScanCachePath(), &cache)
	if cache.Files == nil {
		cache.Files = map[string]qwenScanCacheEntry{}
	}
	next := qwenScanCache{Files: make(map[string]qwenScanCacheEntry)}
	changed := false

	walkFn := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable subtree: skip, a usage estimate must not fail hard
		}
		if d.IsDir() {
			rel, relErr := filepath.Rel(qwenHome, path)
			if relErr == nil && rel != "." && strings.Count(rel, string(filepath.Separator)) >= qwenUsageDirDepth {
				return fs.SkipDir
			}
			return nil
		}
		matched, matchErr := filepath.Match(qwenUsageFilePattern, d.Name())
		if matchErr != nil || !matched {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}

		entry := cache.Files[path]
		inode := usageFileInode(info)
		if (entry.Inode != 0 && inode != 0 && entry.Inode != inode) ||
			entry.Offset < 0 || entry.Offset > info.Size() {
			// Rotated or truncated: every cached count belongs to the old
			// file and must not be carried into the new one.
			entry = qwenScanCacheEntry{}
			changed = true
		}
		if entry.Offset < info.Size() {
			offset, scanErr := scanJSONLFromOffset(path, entry.Offset, func(line []byte) {
				var rec qwenUsageRecord
				if json.Unmarshal(line, &rec) != nil {
					return
				}
				entry.Any = true
				date := qwenRecordDate(rec)
				if label := qwenPlanLabel(rec.AuthType); label != "" && date >= entry.PlanDate {
					entry.Plan, entry.PlanDate = label, date
				}
				if date != "" {
					if entry.Dates == nil {
						entry.Dates = map[string]int{}
					}
					entry.Dates[date]++
				}
			})
			if scanErr == nil || offset > entry.Offset {
				entry.Offset = offset
				entry.Inode = inode
				changed = true
			}
		}

		next.Files[path] = entry
		anyRecord = anyRecord || entry.Any
		if entry.Plan != "" && (plan == "" || entry.PlanDate > planDate) {
			plan, planDate = entry.Plan, entry.PlanDate
		}
		count += entry.Dates[today]
		return nil
	}

	_ = filepath.WalkDir(qwenHome, walkFn)
	if changed || len(next.Files) != len(cache.Files) {
		writeUsageScanCache(qwenScanCachePath(), next)
	}
	return count, plan, anyRecord
}

// FetchQwenUsage reports a local daily request estimate for Qwen Code. The
// count is normalized to a percentage of the configured daily limit so
// remaining-mode display, compact output, and threshold alerts treat it like
// the percent-unit providers; the raw count stays in the message.
func FetchQwenUsage(ctx context.Context) UsageResult {
	return fetchQwenUsageForHome(ctx, "", "qwen")
}

// fetchQwenUsageForHome is FetchQwenUsage for one Qwen home directory; an
// empty home resolves $QWEN_HOME/~/.qwen, a qwen:<name> account row passes
// its own directory. The daily limit stays a global setting.
func fetchQwenUsageForHome(ctx context.Context, home string, provider string) UsageResult {
	qwenHome := strings.TrimSpace(home)
	if qwenHome == "" {
		qwenHome = resolveQwenHome()
	}
	result := UsageResult{
		Provider: provider,
		Period:   "1d",
		Unit:     "percent",
		Source:   "local",
		Status:   "warn",
		Message:  "No data: Qwen Code usage records not found",
	}
	if qwenHome == "" {
		result.Message = "No data: Qwen Code data directory not found"
		return result
	}

	limit := viper.GetInt("qwen_daily_limit")
	if limit <= 0 {
		limit = 100
	}

	count, plan, anyRecord := collectQwenUsage(qwenHome, time.Now())
	if !anyRecord {
		result.SourceDetail = fmt.Sprintf("qwen_home=%s", qwenHome)
		if osDebugEnabled() {
			result.SourceDetail += " (no token-usage files matched)"
		}
		return result
	}

	percent := 0.0
	if limit > 0 {
		percent = float64(count) / float64(limit) * 100
	}
	result.Plan = plan
	if plan != "" {
		result.PlanSource = "local_auth"
	}
	result.Used = fmt.Sprintf("%.0f", percent)
	result.Limit = "100"
	result.Status = "ok"
	result.Message = fmt.Sprintf("Local estimate: %d/%d requests today from Qwen Code token-usage records (this machine only)", count, limit)
	if limit > 0 && count >= limit {
		result.Status = "warn"
		result.Message += "; daily limit likely reached"
	}
	if osDebugEnabled() {
		result.SourceDetail = fmt.Sprintf("qwen_home=%s limit=%d", qwenHome, limit)
	}

	return result
}
