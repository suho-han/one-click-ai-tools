package usage

// Qwen token-usage logs are monthly append-only JSONL files. The menubar
// used to reparse every matched file on every refresh just to count today's
// records; this cache stores per-file date counts and the newest auth
// label, plus the byte offset already parsed.
type qwenScanCache struct {
	Files map[string]qwenScanCacheEntry `json:"files"`
}

type qwenScanCacheEntry struct {
	Inode    uint64         `json:"inode,omitempty"`
	Offset   int64          `json:"offset"`
	Plan     string         `json:"plan,omitempty"`
	PlanDate string         `json:"plan_date,omitempty"`
	Any      bool           `json:"any,omitempty"`
	Dates    map[string]int `json:"dates,omitempty"`
}
