package usage

import (
	"context"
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
	Path   string `json:"path"`
	Inode  uint64 `json:"inode,omitempty"`
	Offset int64  `json:"offset"`
	// LimitsV2 replaced plain percentages that had no reset time; an entry
	// without it is scanned again from the start.
	LimitsV2    *codexLocalRateLimits `json:"limits_v2,omitempty"`
	UpdatedAtMs int64                 `json:"updatedAtMs,omitempty"`
}

// codexLocalWindow is one logged rate-limit window. ExpiresAt is when it reset
// at the latest, in epoch seconds; 0 means the log did not say.
type codexLocalWindow struct {
	Used      string `json:"used,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

type codexLocalRateLimits struct {
	Weekly  codexLocalWindow `json:"weekly"`
	Primary codexLocalWindow `json:"primary"`
}

// current returns the 7d and 5h percentages whose window has not reset yet.
func (l codexLocalRateLimits) current(now time.Time) (weekly, primary string) {
	value := func(w codexLocalWindow) string {
		if w.ExpiresAt > 0 && w.ExpiresAt <= now.Unix() {
			return ""
		}
		return w.Used
	}
	return value(l.Weekly), value(l.Primary)
}

type codexLoggedWindow struct {
	UsedPercent     *float64 `json:"used_percent"`
	WindowMinutes   int      `json:"window_minutes"`
	ResetsAt        int64    `json:"resets_at"`
	ResetsInSeconds int64    `json:"resets_in_seconds"`
}

func (w codexLoggedWindow) at(logged time.Time) codexLocalWindow {
	out := codexLocalWindow{Used: fmt.Sprintf("%.1f", *w.UsedPercent), ExpiresAt: w.ResetsAt}
	if out.ExpiresAt > 0 || logged.IsZero() {
		return out
	}
	if w.ResetsInSeconds > 0 {
		out.ExpiresAt = logged.Unix() + w.ResetsInSeconds
	} else {
		out.ExpiresAt = logged.Unix() + int64(w.WindowMinutes)*60
	}
	return out
}

func applyCodexTokenCountLine(line []byte, state *codexLocalRateLimits) {
	var parsed struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			Type       string `json:"type"`
			RateLimits struct {
				Primary   codexLoggedWindow `json:"primary"`
				Secondary codexLoggedWindow `json:"secondary"`
			} `json:"rate_limits"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(line, &parsed); err != nil {
		return
	}
	if parsed.Type != "event_msg" || parsed.Payload.Type != "token_count" {
		return
	}
	logged, _ := time.Parse(time.RFC3339, parsed.Timestamp)
	secondary := parsed.Payload.RateLimits.Secondary
	hasWeekly := secondary.UsedPercent != nil && secondary.WindowMinutes >= 10080
	if hasWeekly {
		state.Weekly = secondary.at(logged)
	}
	// Older logs omit window_minutes on primary; only trust an explicit
	// window there. Sub-weekly maps to 5h; weekly and longer fills 7d when
	// the secondary did not supply it.
	if p := parsed.Payload.RateLimits.Primary; p.UsedPercent != nil && p.WindowMinutes > 0 {
		if p.WindowMinutes < 10080 {
			state.Primary = p.at(logged)
		} else if !hasWeekly {
			state.Weekly = p.at(logged)
		}
	}
}

// scanCodexLatestLog returns the last 7d and 5h windows found in path,
// reusing the persisted offset so unchanged logs are not reopened.
func scanCodexLatestLog(ctx context.Context, path string) (codexLocalRateLimits, error) {
	info, err := os.Stat(path)
	if err != nil {
		return codexLocalRateLimits{}, err
	}
	inode := usageFileInode(info)

	cache := codexScanCacheEntry{}
	_ = readUsageScanCache(codexScanCachePath(), &cache)
	reset := false
	if cache.Path != path || cache.LimitsV2 == nil || (inode != 0 && cache.Inode != 0 && cache.Inode != inode) ||
		cache.Offset < 0 || cache.Offset > info.Size() {
		// Missing, rotated, or truncated: start over instead of seeking into
		// the middle of a different file.
		cache = codexScanCacheEntry{Path: path, Inode: inode, LimitsV2: &codexLocalRateLimits{}}
		reset = true
	}
	if cache.Offset == info.Size() {
		// An emptied log leaves nothing to scan, but the reset must still
		// reach disk or a regrown file resumes at the old offset.
		if reset {
			writeUsageScanCache(codexScanCachePath(), cache)
		}
		return *cache.LimitsV2, nil
	}

	state := *cache.LimitsV2
	offset, scanErr := scanJSONLFromOffsetContext(ctx, path, cache.Offset, func(line []byte) {
		applyCodexTokenCountLine(line, &state)
	})
	cache.Offset = offset
	cache.LimitsV2 = &state
	cache.Inode = inode
	cache.UpdatedAtMs = time.Now().UnixMilli()
	writeUsageScanCache(codexScanCachePath(), cache)
	return state, scanErr
}
