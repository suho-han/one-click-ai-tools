package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

// userHomeDir is a variable for testing (allows mocking in tests)
var userHomeDir = os.UserHomeDir

const openCodeGoUsageURL = "https://opencode.ai/zen/go/v1/usage"

// openCodeGoAuth represents an auth entry from ~/.local/share/opencode/auth.json.
// Format: {"opencode-go": {"type": "api", "key": "..."}}
type openCodeGoAuth struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// openCodeGoUsageResponse is the API response from https://opencode.ai/zen/go/v1/usage
// Example: {"usage": {"rolling": {"status":"ok","percent":42,"resetsAt":"..."}, ...}}
type openCodeGoUsageResponse struct {
	Usage map[string]openCodeGoWindowUsage `json:"usage"`
}

type openCodeGoWindowUsage struct {
	Status   string  `json:"status"`
	Percent  float64 `json:"percent"`
	ResetsAt string  `json:"resetsAt"`
}

// openCodeGoUsageEndpoint allows overriding the API URL for testing.
var openCodeGoUsageEndpoint = openCodeGoUsageURL

// resolveOpenCodeGoAPIKey tries to find the OpenCode Go API key.
// Priority: OPENCODE_API_KEY env -> ~/.local/share/opencode/auth.json (opencode-go.key)
func resolveOpenCodeGoAPIKey() (string, string) {
	if key := os.Getenv("OPENCODE_API_KEY"); key != "" {
		return key, "env:OPENCODE_API_KEY"
	}

	home, _ := userHomeDir()
	if home == "" {
		return "", ""
	}

	authPath := filepath.Join(home, ".local", "share", "opencode", "auth.json")
	data, err := os.ReadFile(authPath)
	if err != nil {
		return "", ""
	}

	var auths map[string]openCodeGoAuth
	if err := json.Unmarshal(data, &auths); err != nil {
		return "", ""
	}

	if auth, ok := auths["opencode-go"]; ok && auth.Key != "" {
		return auth.Key, "auth.json"
	}

	return "", ""
}

// describeOpenCodeCredential probes the OpenCode Go key chain in fetch
// priority order: OPENCODE_API_KEY -> auth.json (opencode-go entry).
func describeOpenCodeCredential() CredentialStatus {
	authPath := credentialHomePath(".local", "share", "opencode", "auth.json")
	status := credentialStatus([]CredentialSource{
		{
			Kind:     CredentialKindEnv,
			Location: "OPENCODE_API_KEY",
			Found:    credentialEnvFound("OPENCODE_API_KEY"),
		},
		{
			Kind:     CredentialKindFile,
			Location: authPath,
			Found:    authPath != "" && credentialJSONEntryKeyPresent(authPath, "opencode-go"),
		},
	})
	if status.Status == CredentialStatusMissing {
		status.Note = "run 'opencode auth login' or set OPENCODE_API_KEY"
	}
	return status
}

// FetchOpenCodeUsage fetches OpenCode Go quota from the remote API.
// It uses the OpenCode Go usage endpoint with the API key from auth.json or env.
func FetchOpenCodeUsage(ctx context.Context) UsageResult {
	result := UsageResult{
		Provider:   "opencode",
		Plan:       "opencode-go",
		PlanSource: "remote_api",
		Period:     "current",
		Used:       "n/a",
		Limit:      "100",
		Unit:       "percent",
		Source:     "remote",
		Status:     "warn",
		Message:    "No data: OpenCode Go API key not found",
	}

	apiKey, source := resolveOpenCodeGoAPIKey()
	if apiKey == "" {
		result.Message = "No data: OpenCode Go API key not found (set OPENCODE_API_KEY or run opencode auth login)"
		return result
	}

	result.SourceDetail = fmt.Sprintf("auth_source=%s", source)

	// Allow endpoint override for testing
	endpoint := endpointOverride("OCT_OPENCODE_USAGE_ENDPOINT")
	if endpoint == "" {
		endpoint = openCodeGoUsageEndpoint
	}

	resp, err := fetchOpenCodeGoUsage(ctx, endpoint, apiKey)
	if err != nil {
		result.AuthRequired = source == "auth.json" && errors.Is(err, netclient.ErrUnauthorized)
		result.Status = "error"
		result.Used = "n/a"
		result.Message = fmt.Sprintf("API error: %v", err)
		return result
	}

	result.Status = "ok"
	result.Buckets = map[string]string{}
	result.BucketResets = map[string]string{}

	// windows maps the API's response keys to the bucket labels used across
	// oct's usage/menubar display (5h rolling, 7d weekly, 1m monthly).
	windows := []struct {
		apiKey string
		bucket string
	}{
		{"rolling", "5h"},
		{"weekly", "7d"},
		{"monthly", "1m"},
	}

	// A window's status can be "rate-limited" rather than "ok" while still
	// reporting a meaningful percent (e.g. 100% when exhausted), so every
	// window with a non-empty status is surfaced instead of only "ok" ones.
	var nonOK []string
	for _, w := range windows {
		win, ok := resp.Usage[w.apiKey]
		if !ok || strings.TrimSpace(win.Status) == "" {
			continue
		}
		result.Buckets[w.bucket] = fmt.Sprintf("%.0f", win.Percent)
		if win.ResetsAt != "" {
			result.BucketResets[w.bucket] = win.ResetsAt
		}
		if !strings.EqualFold(win.Status, "ok") {
			nonOK = append(nonOK, fmt.Sprintf("%s %s", w.bucket, win.Status))
		}
	}

	switch {
	case result.Buckets["5h"] != "":
		result.Used = result.Buckets["5h"]
	case result.Buckets["7d"] != "":
		result.Used = result.Buckets["7d"]
	case result.Buckets["1m"] != "":
		result.Used = result.Buckets["1m"]
	default:
		return noData(result, "No data: OpenCode Go API reported no usage window")
	}

	result.Message = "Fetched from OpenCode Go API"
	if len(nonOK) > 0 {
		result.Status = "warn"
		result.Message += " (" + strings.Join(nonOK, ", ") + ")"
	}
	if osDebugEnabled() {
		result.SourceDetail = fmt.Sprintf("auth_source=%s endpoint=%s", source, endpoint)
	}

	return result
}

// fetchOpenCodeGoUsage calls the OpenCode Go usage API and parses the response.
func fetchOpenCodeGoUsage(ctx context.Context, endpoint, apiKey string) (*openCodeGoUsageResponse, error) {
	var parsed openCodeGoUsageResponse
	if err := netclient.DefaultClient.GetJSON(ctx, endpoint, map[string]string{
		"Authorization": "Bearer " + apiKey,
		"Accept":        "application/json",
		"User-Agent":    "one-click-tools/1.0",
	}, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Usage) == 0 {
		return nil, fmt.Errorf("empty usage data in response")
	}
	return &parsed, nil
}
