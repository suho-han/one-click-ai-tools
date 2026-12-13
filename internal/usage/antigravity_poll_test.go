package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAntigravityAutomaticPollNeverLaunchesAgy(t *testing.T) {
	for _, state := range []string{"missing", "fresh", "stale", "expired-backoff"} {
		t.Run(state, func(t *testing.T) {
			calls := withMockAntigravityUsageCommand(t, "Gemini Models Weekly Limit Remaining 99% tomorrow", nil)
			now := time.Now()
			switch state {
			case "fresh":
				saveAntigravityLastGoodUsage(map[string]string{"model:Gemini": "1.0"}, nil, now)
			case "stale":
				saveAntigravityLastGoodUsage(map[string]string{"model:Gemini": "1.0"}, nil, now.Add(-24*time.Hour))
			case "expired-backoff":
				markAntigravityAuthFailure(now.Add(-24*time.Hour), "silent auth failed")
			}
			for range 2 {
				FetchAntigravityUsage(t.Context())
			}
			if calls() != 0 {
				t.Fatalf("automatic polls launched agy %d times in %s state", calls(), state)
			}
		})
	}
}

func TestAntigravityAuthHoldPersistsPastDeadline(t *testing.T) {
	for _, age := range []time.Duration{time.Minute, time.Hour, 24 * time.Hour} {
		t.Run(age.String(), func(t *testing.T) {
			withRedirectedAntigravityCache(t)
			now := time.Now()
			markAntigravityAuthFailure(now.Add(-age), "silent auth failed")
			if _, held := antigravityFetchHold(readAntigravityUsageCache()); !held {
				t.Fatal("known auth failure allowed an automatic retry")
			}
		})
	}
}

func TestAntigravityAuthRecordPreservesLastGoodUsage(t *testing.T) {
	for _, age := range []time.Duration{time.Minute, 24 * time.Hour} {
		t.Run(age.String(), func(t *testing.T) {
			withRedirectedAntigravityCache(t)
			fetched := time.Now().Add(-age)
			saveAntigravityLastGoodUsage(map[string]string{"model:Gemini": "42.0"}, map[string]string{"model:Gemini": "tomorrow"}, fetched)
			markAntigravityAuthFailure(time.Now(), "authentication required")
			entry := readAntigravityUsageCache()
			if entry.FetchedAtMs != fetched.UnixMilli() || entry.Buckets["model:Gemini"] != "42.0" || entry.BucketResets["model:Gemini"] != "tomorrow" || entry.BackoffUntilMs == 0 || entry.BackoffReason != "authentication required" {
				t.Fatalf("persisted state: %+v", entry)
			}
		})
	}
}

func TestAntigravityAuthDetailDoesNotPersistOAuthURL(t *testing.T) {
	for _, output := range []string{
		"Authentication required. Please visit the URL to log in:\nhttps://example.invalid/oauth-callback?state=private-state",
		"https://example.invalid/oauth-callback?state=private-state",
	} {
		detail := antigravityAuthFailureDetail(output, nil)
		if strings.Contains(detail, "private-state") || strings.Contains(detail, "https://") {
			t.Fatalf("unsafe detail: %q", detail)
		}
	}
}

func TestAntigravityReconnectSuccessAfterAuthDiagnostics(t *testing.T) {
	withMockAntigravityUsageCommand(t, "Print mode: silent auth failed\nPrint mode: triggering interactive OAuth\nGemini Models Weekly Limit Remaining 80% tomorrow", nil)
	markAntigravityAuthFailure(time.Now(), "silent auth failed")
	result := ReconnectAntigravityUsage(t.Context())
	if result.Status != "ok" || readAntigravityUsageCache().BackoffUntilMs != 0 {
		t.Fatalf("reconnect did not recover: %+v", result)
	}
}

func TestAntigravityReadsLegacyCacheWithoutLaunchingAgy(t *testing.T) {
	for _, version := range []int{0, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			calls := withMockAntigravityUsageCommand(t, "", nil)
			// Given the exact field names written by installed dev and older versions.
			data := fmt.Sprintf(`{"schemaVersion":%d,"fetchedAtMs":%d,"backoffUntilMs":1,"backoffReason":"old failure","buckets":{"model:Gemini":"42.0"},"bucket_resets":{"model:Gemini":"tomorrow"}}`, version, time.Now().UnixMilli())
			if err := os.WriteFile(antigravityCachePath(), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			result := FetchAntigravityUsage(t.Context())
			if calls() != 0 || !result.AuthRequired || result.Source != "cache" || result.Buckets["model:Gemini"] != "42.0" || result.BucketResets["model:Gemini"] != "tomorrow" {
				t.Fatalf("legacy cache: %+v calls=%d", result, calls())
			}
		})
	}
}

func TestAntigravityAuthFailurePersistsOnlyMarker(t *testing.T) {
	path := withRedirectedAntigravityCache(t)
	markAntigravityAuthFailure(time.Now(), "Paste the authorization code secret-code https://example.invalid/oauth?state=secret-state")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret-") || strings.Contains(string(data), "https://") || readAntigravityUsageCache().BackoffReason != "paste the authorization code" {
		t.Fatalf("auth record must contain only a fixed marker")
	}
}

func TestFailedReconnectKeepsAuthHoldAndLastGood(t *testing.T) {
	withMockAntigravityUsageCommand(t, "not quota data", nil)
	saveAntigravityLastGoodUsage(map[string]string{"model:Gemini": "42.0"}, nil, time.Now())
	markAntigravityAuthFailure(time.Now().Add(-24*time.Hour), "silent auth failed")
	result := ReconnectAntigravityUsage(t.Context())
	entry := readAntigravityUsageCache()
	if result.Status == "ok" || entry.BackoffReason == "" || entry.Buckets["model:Gemini"] != "42.0" {
		t.Fatalf("failed reconnect lost state: %+v %+v", result, entry)
	}
}
