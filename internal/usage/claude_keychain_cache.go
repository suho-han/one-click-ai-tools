package usage

import (
	"context"
	"os"
	"sync"
	"time"
)

// The menubar polls usage every minute, and each poll used to spawn
// `security find-generic-password` for the Claude Code keychain item. Cache
// the probe in memory for a short TTL, invalidate when ~/.claude/.credentials.json
// changes, and drop it when the API rejects the keychain token. The output is
// never written to disk.
const (
	claudeKeychainCacheTTL = 5 * time.Minute
	claudeKeychainMissTTL  = 1 * time.Minute
)

type claudeCredentialFileStamp struct {
	Path      string
	Exists    bool
	ModTimeNs int64
	Size      int64
	Inode     uint64
}

func claudeCredsFileStamp(path string) claudeCredentialFileStamp {
	stamp := claudeCredentialFileStamp{Path: path}
	info, err := os.Stat(path)
	if err != nil {
		return stamp
	}
	stamp.Exists = true
	stamp.ModTimeNs = info.ModTime().UnixNano()
	stamp.Size = info.Size()
	stamp.Inode = usageFileInode(info)
	return stamp
}

type claudeKeychainCacheEntry struct {
	Output    []byte
	Found     bool
	FetchedAt time.Time
	Stamp     claudeCredentialFileStamp
}

var (
	claudeKeychainNow = time.Now

	claudeKeychainMu    sync.Mutex
	claudeKeychainEntry claudeKeychainCacheEntry
)

func readClaudeKeychainCredentials(ctx context.Context, credsFile string) ([]byte, bool) {
	stamp := claudeCredsFileStamp(credsFile)
	now := claudeKeychainNow()

	claudeKeychainMu.Lock()
	entry := claudeKeychainEntry
	claudeKeychainMu.Unlock()
	if !entry.FetchedAt.IsZero() && entry.Stamp == stamp {
		ttl := claudeKeychainCacheTTL
		if !entry.Found {
			ttl = claudeKeychainMissTTL
		}
		if now.Sub(entry.FetchedAt) < ttl {
			return append([]byte(nil), entry.Output...), entry.Found
		}
	}

	cmd := execCommand(ctx, "security", "find-generic-password", "-s", "Claude Code-credentials", "-w")
	out, err := cmd.Output()
	found := err == nil && len(out) > 0

	claudeKeychainMu.Lock()
	claudeKeychainEntry = claudeKeychainCacheEntry{
		Output:    append([]byte(nil), out...),
		Found:     found,
		FetchedAt: now,
		Stamp:     stamp,
	}
	claudeKeychainMu.Unlock()
	return out, found
}

func invalidateClaudeKeychainCache() {
	claudeKeychainMu.Lock()
	claudeKeychainEntry = claudeKeychainCacheEntry{}
	claudeKeychainMu.Unlock()
}
