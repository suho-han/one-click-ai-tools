package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Copilot session events live in one events.jsonl per session under
// ~/.copilot/session-state. A menubar refresh used to rescan every file in
// full; this cache keeps per-file message/token totals plus the byte offset
// already parsed, so only appended assistant.message events are counted.
type copilotScanCache struct {
	Files map[string]copilotScanCacheEntry `json:"files"`
}

type copilotScanCacheEntry struct {
	Inode    uint64 `json:"inode,omitempty"`
	Offset   int64  `json:"offset"`
	Messages int    `json:"messages"`
	Tokens   int    `json:"tokens"`
}

func scanCopilotSessionLogs(sessionDir string) (messages int, tokens int, found bool) {
	var logFiles []string
	_ = filepath.Walk(sessionDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if !info.IsDir() && info.Name() == "events.jsonl" {
			logFiles = append(logFiles, path)
		}
		return nil
	})
	if len(logFiles) == 0 {
		return 0, 0, false
	}

	cache := copilotScanCache{}
	_ = readUsageScanCache(copilotScanCachePath(), &cache)
	if cache.Files == nil {
		cache.Files = map[string]copilotScanCacheEntry{}
	}
	next := copilotScanCache{Files: make(map[string]copilotScanCacheEntry, len(logFiles))}
	changed := false

	for _, path := range logFiles {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		entry := cache.Files[path]
		inode := usageFileInode(info)
		if entry.Inode != 0 && inode != 0 && entry.Inode != inode {
			entry = copilotScanCacheEntry{}
		}
		if entry.Offset < 0 || entry.Offset > info.Size() {
			entry = copilotScanCacheEntry{}
		}
		if entry.Offset < info.Size() {
			offset, scanErr := scanJSONLFromOffset(path, entry.Offset, func(line []byte) {
				var event struct {
					Type string `json:"type"`
					Data struct {
						OutputTokens int `json:"outputTokens"`
					} `json:"data"`
				}
				if json.Unmarshal(line, &event) != nil || event.Type != "assistant.message" {
					return
				}
				entry.Messages++
				if event.Data.OutputTokens > 0 {
					entry.Tokens += event.Data.OutputTokens
				}
			})
			if scanErr == nil || offset > entry.Offset {
				entry.Offset = offset
				entry.Inode = inode
				changed = true
			}
		}
		next.Files[path] = entry
		messages += entry.Messages
		tokens += entry.Tokens
	}

	if changed || len(next.Files) != len(cache.Files) {
		writeUsageScanCache(copilotScanCachePath(), next)
	}
	return messages, tokens, true
}
