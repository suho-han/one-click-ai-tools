package usage

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"time"
)

// `cursor-agent about` is a subprocess with a multi-second timeout, and the
// plan rarely changes. Cache a successful probe for a few hours, and a
// failed/unknown probe for less so installing or logging in to the CLI is
// noticed soon. The auth token digest (not the token itself) invalidates the
// cache when the local login changes.
const (
	cursorPlanCacheTTL        = 6 * time.Hour
	cursorPlanFailureCacheTTL = 10 * time.Minute
)

type cursorPlanCacheEntry struct {
	CheckedAtMs int64  `json:"checkedAtMs"`
	Plan        string `json:"plan,omitempty"`
	Source      string `json:"source,omitempty"`
	AuthDigest  string `json:"authDigest,omitempty"`
}

func cursorPlanAuthDigest(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func readCachedCursorPlan(token string, now time.Time) (string, string, bool) {
	cache := cursorPlanCacheEntry{}
	if !readUsageScanCache(cursorPlanCachePath(), &cache) {
		return "", "", false
	}
	if cache.AuthDigest != cursorPlanAuthDigest(token) {
		return "", "", false
	}
	ttl := cursorPlanCacheTTL
	if cache.Plan == "" || cache.Plan == "unknown" {
		ttl = cursorPlanFailureCacheTTL
	}
	if now.Sub(time.UnixMilli(cache.CheckedAtMs)) >= ttl {
		return "", "", false
	}
	plan := cache.Plan
	if plan == "" {
		plan = "unknown"
	}
	source := cache.Source
	if source == "" {
		source = "cursor plan not exposed"
	}
	return plan, source, true
}

func writeCachedCursorPlan(token, plan, source string, now time.Time) {
	writeUsageScanCache(cursorPlanCachePath(), cursorPlanCacheEntry{
		CheckedAtMs: now.UnixMilli(),
		Plan:        plan,
		Source:      source,
		AuthDigest:  cursorPlanAuthDigest(token),
	})
}

// cursorWorkspaceScanCache skips re-reading a workspace-storage root whose
// directory mtime and inode still match: a new or removed session directory
// updates the parent directory metadata, so an unchanged stamp means the
// cached count is still current.
type cursorWorkspaceScanCache struct {
	Roots map[string]cursorWorkspaceRootEntry `json:"roots"`
}

type cursorWorkspaceRootEntry struct {
	Inode     uint64 `json:"inode,omitempty"`
	ModTimeNs int64  `json:"modTimeNs"`
	Count     int    `json:"count"`
}

func readCursorWorkspaceCount(root string, info os.FileInfo, cache cursorWorkspaceScanCache) (cursorWorkspaceRootEntry, bool) {
	entry, ok := cache.Roots[root]
	if !ok {
		return cursorWorkspaceRootEntry{}, false
	}
	inode := usageFileInode(info)
	if entry.Inode != 0 && inode != 0 && entry.Inode != inode {
		return cursorWorkspaceRootEntry{}, false
	}
	if entry.ModTimeNs != info.ModTime().UnixNano() {
		return cursorWorkspaceRootEntry{}, false
	}
	return entry, true
}
