package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
)

// Automatic polls only read this cache; explicit reconnect owns refreshes.
// Legacy backoff fields remain compatible, but auth failures never expire.
const antigravityCacheMaxAge = 6 * time.Hour

type antigravityUsageCacheEntry struct {
	SchemaVersion  int               `json:"schemaVersion,omitempty"`
	FetchedAtMs    int64             `json:"fetchedAtMs"`
	BackoffUntilMs int64             `json:"backoffUntilMs,omitempty"`
	BackoffReason  string            `json:"backoffReason,omitempty"`
	Buckets        map[string]string `json:"buckets,omitempty"`
	BucketResets   map[string]string `json:"bucket_resets,omitempty"`
}

const antigravityCacheSchemaVersion = 2

// antigravityCachePath is a variable so tests can redirect the cache file.
var antigravityCachePath = defaultAntigravityCachePath

func defaultAntigravityCachePath() string {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		if home, homeErr := os.UserHomeDir(); homeErr == nil && strings.TrimSpace(home) != "" {
			base = filepath.Join(home, ".cache")
		}
	}
	return filepath.Join(base, "one-click-tools", "antigravity-usage.json")
}

func readAntigravityUsageCache() antigravityUsageCacheEntry {
	var entry antigravityUsageCacheEntry
	data, err := os.ReadFile(antigravityCachePath())
	if err != nil {
		return entry
	}
	// Best-effort: a corrupt or partially written cache behaves like a
	// missing one.
	_ = json.Unmarshal(data, &entry)
	return entry
}

func writeAntigravityUsageCache(entry antigravityUsageCacheEntry) {
	path := antigravityCachePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	// Atomic write: a crash mid-write must not lose the recorded
	// state (for claude, the 429 backoff deadline) or leave a truncated
	// cache that reads back as "no cache".
	_ = fsutil.WriteFileAtomic(path, data, 0o600)
}

func saveAntigravityLastGoodUsage(buckets, resets map[string]string, now time.Time) {
	if len(buckets) == 0 {
		return
	}
	// Only a successful explicit reconnect clears the auth hold.
	writeAntigravityUsageCache(antigravityUsageCacheEntry{
		SchemaVersion: antigravityCacheSchemaVersion,
		FetchedAtMs:   now.UnixMilli(),
		Buckets:       buckets,
		BucketResets:  resets,
	})
}

// antigravityFetchHold keeps even expired legacy auth records held until a
// successful explicit reconnect. Never expose legacy raw diagnostic strings.
func antigravityFetchHold(entry antigravityUsageCacheEntry) (reason string, authRequired bool) {
	if entry.BackoffUntilMs != 0 || entry.BackoffReason != "" {
		return "Antigravity auth check paused; run `oct usage reconnect antigravity` in a terminal to re-authenticate", true
	}
	return "Run `oct usage reconnect antigravity` in a terminal to refresh cached usage", false
}

// serveAntigravityCachedUsage turns the last good buckets into a result while
// the live fetch is on hold. Mirrors lastGoodClaudeUsage.
func serveAntigravityCachedUsage(base UsageResult, entry antigravityUsageCacheEntry, now time.Time, holdReason string) (UsageResult, bool) {
	if len(entry.Buckets) == 0 {
		return base, false
	}
	fetchedAt := time.UnixMilli(entry.FetchedAtMs)
	if now.Sub(fetchedAt) > antigravityCacheMaxAge {
		return base, false
	}

	result := base
	if !result.AuthRequired {
		result.Status = "ok"
	}
	result.Source = "cache"
	result.Unit = "percent"
	result.Limit = "100"
	result.Buckets = entry.Buckets
	result.BucketResets = entry.BucketResets
	result.Used = maxAntigravityBucketUsed(entry.Buckets)
	result.Message = fmt.Sprintf("Cached Antigravity usage from %s (%s)", fetchedAt.Format("15:04"), holdReason)
	return result, true
}

func maxAntigravityBucketUsed(buckets map[string]string) string {
	maxUsed := 0.0
	for _, value := range buckets {
		used, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err == nil && used > maxUsed {
			maxUsed = used
		}
	}
	return fmt.Sprintf("%.1f", maxUsed)
}

// markAntigravityAuthFailure records an indefinite hold while preserving quotas.
// The legacy deadline is retained for older installed readers.
func markAntigravityAuthFailure(now time.Time, detail string) {
	entry := readAntigravityUsageCache()
	entry.BackoffUntilMs = now.Add(30 * time.Minute).UnixMilli()
	entry.BackoffReason = antigravityAuthFailureDetail(detail, nil)
	if entry.FetchedAtMs == 0 {
		entry.FetchedAtMs = now.UnixMilli()
	}
	writeAntigravityUsageCache(entry)
}

// antigravityAuthFailureMarkers are lowercase fragments that identify an
// auth-problem run, based on agy's own diagnostics (printmode silent auth,
// keyring auth, the browser login fallback).
var antigravityAuthFailureMarkers = []string{
	"not logged in",
	"silent auth failed",
	"cannot complete interactive login",
	"no controlling terminal",
	"authentication required",
	"authentication failed",
	"login required",
	"failed to open browser",
	"could not open browser automatically",
	"oauth-callback",
	"not authenticated",
	"triggering interactive oauth",
	"waiting for authentication",
	"paste the authorization code",
}

// isAntigravityAuthFailure classifies an `agy --print /usage` run as an
// auth failure when its combined output carries an auth-problem marker.
func isAntigravityAuthFailure(output string, err error) bool {
	combined := strings.ToLower(output)
	if err != nil {
		combined += "\n" + strings.ToLower(err.Error())
	}
	for _, marker := range antigravityAuthFailureMarkers {
		if strings.Contains(combined, marker) {
			return true
		}
	}
	return false
}

// antigravityAuthFailureDetail returns only a fixed marker. Diagnostics can
// contain OAuth URLs, state, or codes and must never be persisted.
func antigravityAuthFailureDetail(output string, err error) string {
	combined := strings.ToLower(output)
	if err != nil {
		combined += "\n" + strings.ToLower(err.Error())
	}
	for _, marker := range antigravityAuthFailureMarkers {
		if strings.Contains(combined, marker) {
			return marker
		}
	}
	return "authentication failed"
}
