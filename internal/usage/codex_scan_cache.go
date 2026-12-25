package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// codexScanCacheEntry is the persisted incremental state for the latest
// Codex session log. The menubar re-reads the same growing rollout file every
// minute; resuming at Offset means a refresh only parses newly appended
// token_count events.
type codexScanCacheEntry struct {
	Path        string `json:"path"`
	Inode       uint64 `json:"inode,omitempty"`
	Offset      int64  `json:"offset"`
	Weekly      string `json:"weekly,omitempty"`
	Primary     string `json:"primary,omitempty"`
	UpdatedAtMs int64  `json:"updatedAtMs,omitempty"`
}

type codexLocalRateLimits struct {
	weekly  string
	primary string
}

func applyCodexTokenCountLine(line []byte, state *codexLocalRateLimits) {
	var parsed struct {
		Type    string `json:"type"`
		Payload struct {
			Type       string `json:"type"`
			RateLimits struct {
				Primary struct {
					UsedPercent   float64 `json:"used_percent"`
					WindowMinutes int     `json:"window_minutes"`
				} `json:"primary"`
				Secondary struct {
					UsedPercent   float64 `json:"used_percent"`
					WindowMinutes int     `json:"window_minutes"`
				} `json:"secondary"`
			} `json:"rate_limits"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(line, &parsed); err != nil {
		return
	}
	if parsed.Type != "event_msg" || parsed.Payload.Type != "token_count" {
		return
	}
	if parsed.Payload.RateLimits.Secondary.UsedPercent > 0 && parsed.Payload.RateLimits.Secondary.WindowMinutes >= 10080 {
		state.weekly = fmt.Sprintf("%.1f", parsed.Payload.RateLimits.Secondary.UsedPercent)
	}
	// Older logs omit window_minutes on primary; only trust an explicit
	// window there. Sub-weekly maps to 5h; weekly and longer fills 7d when
	// the secondary did not already supply it.
	if p := parsed.Payload.RateLimits.Primary; p.UsedPercent > 0 && p.WindowMinutes > 0 {
		if p.WindowMinutes < 10080 {
			state.primary = fmt.Sprintf("%.1f", p.UsedPercent)
		} else if state.weekly == "" {
			state.weekly = fmt.Sprintf("%.1f", p.UsedPercent)
		}
	}
}

// scanCodexLatestLog returns the last 7d and 5h percentages found in path,
// reusing the persisted offset so unchanged logs are not reopened.
func scanCodexLatestLog(path string) (string, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", "", err
	}
	inode := usageFileInode(info)

	cache := codexScanCacheEntry{}
	_ = readUsageScanCache(codexScanCachePath(), &cache)
	reset := false
	if cache.Path != path || (inode != 0 && cache.Inode != 0 && cache.Inode != inode) ||
		cache.Offset < 0 || cache.Offset > info.Size() {
		// Missing, rotated, or truncated: start over instead of seeking into
		// the middle of a different file.
		cache = codexScanCacheEntry{Path: path, Inode: inode}
		reset = true
	}
	if cache.Offset == info.Size() {
		// An emptied log leaves nothing to scan, but the reset must still
		// reach disk or a regrown file resumes at the old offset.
		if reset {
			writeUsageScanCache(codexScanCachePath(), cache)
		}
		return cache.Weekly, cache.Primary, nil
	}

	state := codexLocalRateLimits{weekly: cache.Weekly, primary: cache.Primary}
	offset, scanErr := scanJSONLFromOffset(path, cache.Offset, func(line []byte) {
		applyCodexTokenCountLine(line, &state)
	})
	cache.Offset = offset
	cache.Weekly = state.weekly
	cache.Primary = state.primary
	cache.Inode = inode
	cache.UpdatedAtMs = time.Now().UnixMilli()
	writeUsageScanCache(codexScanCachePath(), cache)
	return state.weekly, state.primary, scanErr
}
