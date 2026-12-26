package usage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/suho-han/one-click-ai-tools/internal/fsutil"
)

// Local provider log scans (Codex sessions, Copilot session events, Qwen
// token-usage records) are repeated every refresh by both `oct usage` and the
// menubar. Their files are append-only, so a small persisted cache records
// the last scanned byte offset and the values derived so far; an unchanged
// file is then skipped without opening it, and a grown file only parses the
// appended lines. Bumping the schema version invalidates every provider cache
// at once when the cached shape changes.
const usageScanCacheSchemaVersion = 1

type usageScanCacheEnvelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	Data          json.RawMessage `json:"data"`
}

// Cache paths are variables so tests can redirect them away from the real
// user cache directory, matching the antigravity/claude cache pattern.
var (
	codexScanCachePath           = defaultCodexScanCachePath
	copilotScanCachePath         = defaultCopilotScanCachePath
	qwenScanCachePath            = defaultQwenScanCachePath
	cursorPlanCachePath          = defaultCursorPlanCachePath
	cursorWorkspaceScanCachePath = defaultCursorWorkspaceScanCachePath
)

func defaultUsageScanCachePath(name string) string {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		if home, homeErr := os.UserHomeDir(); homeErr == nil && strings.TrimSpace(home) != "" {
			base = filepath.Join(home, ".cache")
		}
	}
	return filepath.Join(base, "one-click-tools", name)
}

func defaultCodexScanCachePath() string {
	// oct 0.1.13 and earlier cannot read this format and would report 0% from
	// it, so the file does not share their name.
	return defaultUsageScanCachePath("codex-scan-cache-v2.json")
}

func defaultCopilotScanCachePath() string {
	return defaultUsageScanCachePath("copilot-scan-cache.json")
}

func defaultQwenScanCachePath() string {
	return defaultUsageScanCachePath("qwen-scan-cache.json")
}

func defaultCursorPlanCachePath() string {
	return defaultUsageScanCachePath("cursor-plan-cache.json")
}

func defaultCursorWorkspaceScanCachePath() string {
	return defaultUsageScanCachePath("cursor-workspace-cache.json")
}

func readUsageScanCache(path string, dst any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var envelope usageScanCacheEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.SchemaVersion != usageScanCacheSchemaVersion {
		return false
	}
	return json.Unmarshal(envelope.Data, dst) == nil
}

func writeUsageScanCache(path string, src any) {
	data, err := json.Marshal(src)
	if err != nil {
		return
	}
	envelope, err := json.Marshal(usageScanCacheEnvelope{
		SchemaVersion: usageScanCacheSchemaVersion,
		Data:          data,
	})
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	// Best-effort: the cache only saves work, so a failed write is ignored.
	_ = fsutil.WriteFileAtomic(path, envelope, 0o600)
}

// usageFileInode returns the platform inode when the stat result exposes one
// (unix), and 0 otherwise. A 0 inode means callers fall back to path + size
// checks, which still handles appends but cannot detect every rotation.
func usageFileInode(info os.FileInfo) uint64 {
	if info == nil {
		return 0
	}
	value := reflect.ValueOf(info.Sys())
	if !value.IsValid() {
		return 0
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return 0
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return 0
	}
	field := value.FieldByName("Ino")
	if !field.IsValid() || !field.CanUint() {
		return 0
	}
	return field.Uint()
}

// scanJSONLFromOffset parses complete newline-terminated lines from offset
// onward and returns the offset after the last complete line. A partial final
// line is left unconsumed so the next scan sees it whole once the writer
// finishes it.
func scanJSONLFromOffset(path string, offset int64, fn func(line []byte)) (int64, error) {
	return scanJSONLFromOffsetContext(context.Background(), path, offset, fn)
}

// scanJSONLFromOffsetContext is scanJSONLFromOffset with cancellation support
// so a long local session scan can stop before the fetch deadline.
func scanJSONLFromOffsetContext(ctx context.Context, path string, offset int64, fn func(line []byte)) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return offset, err
	}
	file, err := os.Open(path)
	if err != nil {
		return offset, err
	}
	defer file.Close()

	if offset > 0 {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return offset, err
		}
	}

	reader := bufio.NewReaderSize(file, 64*1024)
	next := offset
	for {
		if err := ctx.Err(); err != nil {
			return next, err
		}
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 {
				fn(trimmed)
			}
			next += int64(len(line))
		}
		if readErr != nil {
			if readErr == io.EOF {
				return next, nil
			}
			return next, readErr
		}
	}
}
