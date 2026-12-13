package usage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/suho-han/one-click-ai-tools/internal/execenv"
)

// Interactive input and diagnostics are exposed only for an explicit reconnect.
// Keep the captured copy for classification without storing OAuth URLs in cache.
func antigravityReconnectOutput(parent context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := execenv.CommandContext(ctx, name, args...)
	var output bytes.Buffer
	cmd.Stdin = os.Stdin
	writer := io.MultiWriter(os.Stderr, &output)
	cmd.Stdout = writer
	cmd.Stderr = writer
	// Bound Wait if agy leaves a child holding its output pipes after timeout.
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return output.String(), err
}

var antigravityUsageCommandOutput = antigravityReconnectOutput

// ReconnectAntigravityUsage is the sole explicit, potentially interactive refresh.
// Bound both waiting for another reconnect and running agy to two minutes.
func ReconnectAntigravityUsage(parent context.Context) UsageResult {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	result := baseAntigravityUsageResult()
	if refreshed, ok := fetchAntigravityCLIUsage(ctx, result); ok {
		return refreshed
	}
	return result
}

func fetchAntigravityCLIUsage(ctx context.Context, base UsageResult) (UsageResult, bool) {
	unlock, err := lockAntigravityUsage(ctx)
	if err != nil {
		base.Message = "No data: Antigravity usage unavailable (refresh lock unavailable)"
		return base, true
	}
	defer unlock()
	out, err := antigravityUsageCommandOutput(ctx, 2*time.Minute, "agy", "--print", "/usage")
	rows := parseAntigravityCLIUsage(out)
	if (err != nil || len(rows) == 0) && isAntigravityAuthFailure(out, err) {
		detail := antigravityAuthFailureDetail(out, err)
		markAntigravityAuthFailure(time.Now(), detail)
		base.AuthRequired = true
		base.Message = fmt.Sprintf("Antigravity auth failed (%s); run `oct usage reconnect antigravity` to re-authenticate.", detail)
		return base, true
	}
	if err != nil || strings.TrimSpace(out) == "" {
		return base, false
	}

	if len(rows) == 0 {
		return base, false
	}

	result := base
	result.Status = "ok"
	result.Source = "agy-cli"
	result.Unit = "percent"
	result.Limit = "100"
	result.Buckets = map[string]string{}
	result.BucketResets = map[string]string{}
	result.Message = "Usage parsed from agy --print /usage"

	maxUsed := 0.0
	debugParts := make([]string, 0, len(rows))
	for _, row := range rows {
		used := UsedFromRemainingPercent(row.Remaining)
		if used > maxUsed {
			maxUsed = used
		}
		key := antigravityCLIUsageBucketKey(row)
		result.Buckets[key] = fmt.Sprintf("%.1f", used)
		if strings.TrimSpace(row.ResetTime) != "" {
			result.BucketResets[key] = strings.TrimSpace(row.ResetTime)
		}
		debugParts = append(debugParts, fmt.Sprintf("%s remaining=%.1f reset=%s", strings.TrimPrefix(key, "model:"), row.Remaining, row.ResetTime))
	}
	result.Used = fmt.Sprintf("%.1f", maxUsed)
	if len(result.BucketResets) == 0 {
		result.BucketResets = nil
	}
	if osDebugEnabled() {
		result.SourceDetail = strings.Join(debugParts, ";")
	}
	saveAntigravityLastGoodUsage(result.Buckets, result.BucketResets, time.Now())
	return result, true
}
