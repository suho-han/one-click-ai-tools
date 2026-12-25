package usage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// echoKeyServer rejects every request with a body quoting the credential it
// received. 400, because netclient drops the body on 401 and retries 5xx.
func echoKeyServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, "bad key %s", strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	}))
	t.Cleanup(server.Close)
	return server
}

func assertKeyMasked(t *testing.T, result UsageResult, key string) {
	t.Helper()
	if result.Status != "error" || !strings.Contains(result.Message, "bad key") {
		t.Fatalf("expected the echoed error body, got status=%q message=%q", result.Status, result.Message)
	}
	if strings.Contains(result.Message, key) {
		t.Errorf("message leaks the credential: %q", result.Message)
	}
}

func TestFetchMasksEchoedTokenCredential(t *testing.T) {
	const key = "fake-key-do-not-use-0123456789"
	for _, tt := range []struct{ provider, keyEnv, endpointEnv string }{
		{"commandcode", "COMMAND_CODE_API_KEY", "OCT_COMMANDCODE_API_BASE_URL"},
		{"deepseek", "DEEPSEEK_API_KEY", "OCT_DEEPSEEK_BALANCE_ENDPOINT"},
		{"grok", "GROK_OAUTH_TOKEN", "OCT_GROK_USAGE_ENDPOINT"},
		{"kimi", "KIMI_CODE_API_KEY", "OCT_KIMI_USAGE_ENDPOINT"},
		{"minimax", "MINIMAX_CODING_API_KEY", "OCT_MINIMAX_USAGE_ENDPOINT"},
		{"mmx", "MINIMAX_CODING_API_KEY", "OCT_MINIMAX_USAGE_ENDPOINT"},
		{"openrouter", "OPENROUTER_API_KEY", "OCT_OPENROUTER_USAGE_ENDPOINT"},
		{"zai", "ZAI_API_KEY", "OCT_ZAI_USAGE_ENDPOINT"},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			t.Setenv(tt.keyEnv, key)
			t.Setenv(tt.endpointEnv, echoKeyServer(t).URL)
			assertKeyMasked(t, providerFetchers[tt.provider](t.Context()), key)
		})
	}

	// Surrounding whitespace is trimmed on the wire, so the echo is too.
	t.Run("padded env key", func(t *testing.T) {
		t.Setenv("DEEPSEEK_API_KEY", " "+key+" ")
		t.Setenv("OCT_DEEPSEEK_BALANCE_ENDPOINT", echoKeyServer(t).URL)
		assertKeyMasked(t, providerFetchers["deepseek"](t.Context()), key)
	})
}

func TestFetchForAccountMasksEchoedTokenCredential(t *testing.T) {
	const key = "fake-account-key-do-not-use-42"
	for _, tt := range []struct{ provider, file, content, endpointEnv string }{
		{"grok", "auth.json", `{"https://auth.x.ai::client":{"key":"` + key + `"}}`, "OCT_GROK_USAGE_ENDPOINT"},
		{"kimi", "credentials/kimi-code.json", `{"access_token":"` + key + `"}`, "OCT_KIMI_USAGE_ENDPOINT"},
	} {
		t.Run(tt.provider, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, tt.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(tt.endpointEnv, echoKeyServer(t).URL)

			var fetch func(context.Context, Account) UsageResult
			for _, p := range providers {
				if p.Name == tt.provider {
					fetch = p.FetchForAccount
				}
			}
			assertKeyMasked(t, fetch(t.Context(), Account{Provider: tt.provider, Name: "second", Home: home}), key)
		})
	}
}

// netclient cuts error bodies at 160 bytes before masking runs, so an echoed
// key can arrive as a prefix followed by "...".
func TestFetchMasksTruncatedTokenCredential(t *testing.T) {
	const key = "fake-key-do-not-use-0123456789"
	const lead = "bad key "
	for _, visible := range []int{6, 7, 12, 19, 25, len(key) - 1} {
		t.Run(fmt.Sprint(visible), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				echoed := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
				fmt.Fprint(w, lead+strings.Repeat("x", 160-len(lead)-visible)+echoed)
			}))
			defer server.Close()
			t.Setenv("DEEPSEEK_API_KEY", key)
			t.Setenv("OCT_DEEPSEEK_BALANCE_ENDPOINT", server.URL)

			fetched := providerFetchers["deepseek"](t.Context()).Message
			tested := TestTokenCredential(t.Context(), "deepseek").Message
			for _, message := range []string{fetched, tested} {
				if !strings.HasSuffix(message, "x[redacted]...") || strings.Contains(message, key[:6]) {
					t.Errorf("message leaks a cut-off credential: %q", message)
				}
			}
		})
	}
}

func TestRedactCredentialMessagePartialKey(t *testing.T) {
	const key = `fake.key/do+not="use"`
	for _, tt := range []struct{ name, in, want string }{
		{"at end", "bad fake.key/do", "bad [redacted]"},
		{"before marker", "bad fake.k...", "bad [redacted]..."},
		{"cut after a dot", "bad fake.key....", "bad [redacted]...."},
		{"full then cut", key + " fake.key/...", "[redacted] [redacted]..."},
		{"query escaped", "bad fake.key%2Fdo%2...", "bad [redacted]..."},
		{"path escaped", "bad fake.key%2Fdo+not=%2...", "bad [redacted]..."},
		{"json escaped", `bad fake.key/do+not=\"us...`, "bad [redacted]..."},
		{"under six", "bad fake....", "bad fake...."},
		{"mid message", "bad fake.key/do then more", "bad fake.key/do then more"},
	} {
		if got := redactCredentialMessage(tt.in, key); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestRedactLongCredentialStaysCheap(t *testing.T) {
	key := strings.Repeat("k9", 4096)
	if got := redactCredentialMessage("bad key "+key[:40]+truncationMarker, key); got != "bad key [redacted]"+truncationMarker {
		t.Fatalf("message = %q", got)
	}
	if got := testing.AllocsPerRun(5, func() { redactCredentialMessage("request failed", key) }); got > 200 {
		t.Fatalf("masking a short message made %.0f allocations", got)
	}
}
