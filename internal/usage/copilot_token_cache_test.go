package usage

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/netclient"
)

// copilotGhTokenTestSetup makes FetchCopilotUsage take its token from a fake
// gh that returns "fake-old-token" once and "fake-new-token" afterwards, and
// answers each API path with the status picked by statusFor. It returns the
// number of fake gh invocations.
func copilotGhTokenTestSetup(t *testing.T, statusFor func(path, token string) int) *int {
	t.Helper()
	isolateCredentialHome(t)
	viper.Reset()
	t.Cleanup(viper.Reset)
	for _, key := range []string{"GITHUB_USER", "GH_TOKEN", "GH_HOST", "OCT_COPILOT_USER_ENDPOINT"} {
		t.Setenv(key, "")
	}
	resetCopilotGhTokenCache()
	t.Cleanup(resetCopilotGhTokenCache)

	calls := 0
	origCommand := copilotGhTokenCommand
	t.Cleanup(func() { copilotGhTokenCommand = origCommand })
	copilotGhTokenCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
		calls++
		if calls == 1 {
			return "fake-old-token\n", nil
		}
		return "fake-new-token\n", nil
	}

	previous := netclient.DefaultClient
	t.Cleanup(func() { netclient.DefaultClient = previous })
	netclient.DefaultClient = &netclient.Client{HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		body := `{}`
		switch r.URL.Path {
		case "/user":
			body = `{"login":"octo"}`
		case "/users/octo/settings/billing/premium_request/usage":
			body = `{"usage_items":[]}`
		}
		return &http.Response{StatusCode: statusFor(r.URL.Path, token), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	return &calls
}

func TestFetchCopilotUsageDropsRejectedGhToken(t *testing.T) {
	for _, tc := range []struct {
		name, rejectPath, user, ghToken string
	}{
		{name: "user request", rejectPath: "/user"},
		// GH_TOKEN narrows the reconnect offer but not the cache drop.
		{name: "billing request", rejectPath: "/users/octo/settings/billing/premium_request/usage", user: "octo", ghToken: "fake-env-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := copilotGhTokenTestSetup(t, func(path, token string) int {
				if path == "/copilot_internal/user" || (path == tc.rejectPath && token == "fake-old-token") {
					return http.StatusUnauthorized
				}
				return http.StatusOK
			})
			t.Setenv("GITHUB_USER", tc.user)
			t.Setenv("GH_TOKEN", tc.ghToken)

			if result := FetchCopilotUsage(t.Context()); result.Status != "error" {
				t.Fatalf("rejected token fetch = %+v, want error", result)
			}
			result := FetchCopilotUsage(t.Context())
			if result.Status != "ok" || *calls != 2 {
				t.Fatalf("fetch after 401: status %q message %q gh calls %d, want ok/2", result.Status, result.Message, *calls)
			}
		})
	}
}

func TestFetchCopilotUsageKeepsGhTokenOnQuotaOnly401(t *testing.T) {
	calls := copilotGhTokenTestSetup(t, func(path, token string) int {
		if path == "/copilot_internal/user" {
			return http.StatusUnauthorized
		}
		return http.StatusOK
	})

	for range 2 {
		if result := FetchCopilotUsage(t.Context()); result.Status != "ok" {
			t.Fatalf("quota-only 401 fetch = %+v, want ok", result)
		}
	}
	if *calls != 1 {
		t.Fatalf("gh auth token called %d times, want 1", *calls)
	}
}
