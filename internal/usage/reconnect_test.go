package usage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

func TestReconnectRequiresRejectedCLIManagedCredential(t *testing.T) {
	home := isolateCredentialHome(t)
	// The copilot case caches the stub gh token package-wide.
	resetCopilotGhTokenCache()
	t.Cleanup(resetCopilotGhTokenCache)
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("PATH", home)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GH_HOST", "")
	t.Setenv("APPDATA", home)
	files := map[string]string{
		".commandcode/auth.json":                `{"apiKey":"fixture"}`,
		".kimi-code/credentials/kimi-code.json": `{"access_token":"fixture"}`,
		".local/share/opencode/auth.json":       `{"zai":{"key":"fixture"},"opencode-go":{"key":"fixture"}}`,
		".grok/auth.json":                       `{"https://auth.x.ai":{"key":"fixture"}}`,
		".config/cursor/auth.json":              `{"accessToken":"fixture"}`,
		"cursor/auth.json":                      `{"accessToken":"fixture"}`,
		"gh":                                    "#!/bin/sh\n[ \"$*\" = 'auth token' ] && echo fixture\n",
	}
	for name, body := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	status := http.StatusUnauthorized
	previous := netclient.DefaultClient
	t.Cleanup(func() { netclient.DefaultClient = previous })
	netclient.DefaultClient = &netclient.Client{HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("HTTP 401"))}, nil
	})}}
	for _, tc := range []struct {
		name, override string
		fetch          func(context.Context) UsageResult
	}{
		{"commandcode", "COMMAND_CODE_API_KEY", FetchCommandCodeUsage},
		{"kimi", "KIMI_CODE_API_KEY", FetchKimiUsage},
		{"grok", "GROK_OAUTH_TOKEN", FetchGrokUsage},
		{"opencode", "OPENCODE_API_KEY", FetchOpenCodeUsage},
		{"zai", "ZAI_API_KEY", FetchZaiUsage},
		{"cursor", "OCT_CURSOR_USAGE_URL", FetchCursorUsage},
		{"copilot", "GITHUB_TOKEN", FetchCopilotUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && tc.name == "copilot" {
				t.Skip("uses a shell stub for gh")
			}
			for _, status = range []int{401, 403, 429, 500} {
				result := tc.fetch(t.Context())
				if result.AuthRequired != (status == 401) {
					t.Fatalf("HTTP %d: auth_required=%v", status, result.AuthRequired)
				}
			}
			status = 401
			t.Setenv(tc.override, "https://example.invalid")
			if tc.fetch(t.Context()).AuthRequired {
				t.Fatal("login cannot change an environment override")
			}
			if tc.name == "cursor" || tc.name == "opencode" {
				return
			}
			t.Setenv(tc.override, "")
			path := ProviderCredentialConfigPath(tc.name)
			viper.Set(path, "fixture")
			t.Cleanup(func() { viper.Set(path, nil) })
			if tc.fetch(t.Context()).AuthRequired {
				t.Fatal("login cannot change an oct-configured key")
			}
		})
	}
}

func TestClaudeRejectedEnvironmentTokenDoesNotOfferLogin(t *testing.T) {
	claudeCacheTestSetup(t)
	t.Cleanup(mockClaudeUsageCommand(t, "", errors.New("unavailable")))
	calls := 0
	claudeCacheTestClient(t, http.StatusUnauthorized, "", &calls)
	if result := FetchClaudeUsage(t.Context()); calls != 1 || result.AuthRequired || !strings.Contains(result.Message, "CLAUDE_API_TOKEN") {
		t.Fatalf("unactionable Claude token: %d requests, %+v", calls, result)
	}
}
