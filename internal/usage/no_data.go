package usage

import "time"

// noData marks a result that has no measurement behind it. Consumers must not
// read it as 0% used.
func noData(result UsageResult, message string) UsageResult {
	result.Status = "warn"
	result.Used = "n/a"
	result.Message = message
	result.Buckets = nil
	result.BucketResets = nil
	return result
}

// dropExpiredWindows removes cached windows that have reset since they were
// read, because their percentage no longer applies.
func dropExpiredWindows(buckets, resets map[string]string, now time.Time) {
	for window, raw := range resets {
		if reset, ok := parseBucketResetTime(raw); ok && !reset.After(now) {
			delete(buckets, window)
			delete(resets, window)
		}
	}
}
