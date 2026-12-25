package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/viper"
)

func TestResetCreditZeroAvailableNeverSpends(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"tokens":{"access_token":"work-token","account_id":"work"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("OCT_TELEMETRY_SOURCE", "")
	viper.Set("accounts", map[string][]map[string]string{"codex": {{"name": "work", "home": home}}})
	t.Cleanup(func() { viper.Set("accounts", nil) })

	var consumed atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rate-limit-reset-credits":
			fmt.Fprint(w, `{"available_count":0,"credits":[]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/rate-limit-reset-credits/consume":
			consumed.Add(1)
			fmt.Fprint(w, `{"code":"reset","windows_reset":0}`)
		case r.Method == http.MethodGet && r.URL.Path == "/usage":
			fmt.Fprint(w, `{"plan_type":"plus","rate_limit_reset_credits":{"available_count":0}}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	t.Setenv("OCT_CODEX_USAGE_ENDPOINT", server.URL+"/usage")

	original := usageResetCreditFlags
	t.Cleanup(func() { usageResetCreditFlags = original })
	previousContext := usageResetCreditCmd.Context()
	usageResetCreditCmd.SetContext(t.Context())
	t.Cleanup(func() { usageResetCreditCmd.SetContext(previousContext) })

	const want = "reset credit on codex: no reset credits available; nothing was spent"
	for _, tc := range []struct {
		name      string
		yes, json bool
		wantErr   bool
	}{
		{name: "yes", yes: true, wantErr: true},
		{name: "yes json", yes: true, json: true, wantErr: true},
		{name: "interactive", wantErr: true},
		{name: "list only", json: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			consumed.Store(0)
			usageResetCreditFlags.provider, usageResetCreditFlags.target = "codex", ""
			usageResetCreditFlags.yes, usageResetCreditFlags.json = tc.yes, tc.json
			var runErr error
			output := captureCommandStdout(t, func() { runErr = runUsageResetCredit(usageResetCreditCmd, nil) })
			if got := consumed.Load(); got != 0 {
				t.Errorf("consume requests = %d, want 0", got)
			}
			if strings.Contains(output, "Spend 1 of") {
				t.Errorf("prompted with no credits: %q", output)
			}
			if tc.wantErr {
				if runErr == nil || runErr.Error() != want {
					t.Errorf("error = %v, want %q", runErr, want)
				}
			} else if runErr != nil {
				t.Fatal(runErr)
			}
			if !tc.json {
				return
			}
			var out resetCreditOutput
			if err := json.Unmarshal([]byte(output), &out); err != nil {
				if tc.wantErr && output == "" {
					return // failures report through the returned error only
				}
				t.Fatalf("bad JSON %q: %v", output, err)
			}
			if out.Consumed || out.AvailableCountBefore != 0 {
				t.Errorf("unexpected JSON: %+v", out)
			}
		})
	}
}
