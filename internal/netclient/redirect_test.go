package netclient

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// redirectCredentialHeaders mirrors every header the usage fetchers attach
// that identifies the user or the client. Only Authorization is a secret.
var redirectCredentialHeaders = map[string]string{
	"Authorization":      "Bearer secret-token",
	"ChatGPT-Account-Id": "account-id",
	"x-xai-token-auth":   "xai-grok-cli",
}

// redirectTarget records what reached the second hop.
type redirectTarget struct {
	hits   int32
	header http.Header
}

func (rt *redirectTarget) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	atomic.AddInt32(&rt.hits, 1)
	rt.header = r.Header.Clone()
	_, _ = w.Write([]byte(`{}`))
}

// sharedClientWith returns a copy of the shared client, so its redirect
// policy is what runs, with only the transport swapped for the test.
func sharedClientWith(transport http.RoundTripper) *Client {
	hc := *DefaultClient.HTTPClient
	hc.Transport = transport
	return &Client{HTTPClient: &hc, MaxRetries: 3}
}

func redirectingTo(target *string, hits *int32) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		http.Redirect(w, r, *target, http.StatusFound)
	})
}

func getWithCredentials(t *testing.T, c *Client, rawURL string) error {
	t.Helper()
	var out map[string]any
	return c.GetJSON(context.Background(), rawURL, redirectCredentialHeaders, &out)
}

func TestRedirectRefusesHTTPSDowngrade(t *testing.T) {
	noRetrySleep(t)
	target := &redirectTarget{}
	plain := httptest.NewServer(target)
	defer plain.Close()

	var firstHits int32
	location := plain.URL
	secure := httptest.NewTLSServer(redirectingTo(&location, &firstHits))
	defer secure.Close()

	err := getWithCredentials(t, sharedClientWith(secure.Client().Transport), secure.URL)

	if got := atomic.LoadInt32(&target.hits); got != 0 {
		t.Errorf("plain http server was reached %d time(s), Authorization = %q", got, target.header.Get("Authorization"))
	}
	if err == nil || !strings.Contains(err.Error(), "https to http") {
		t.Errorf("err = %v, want a refused https to http redirect", err)
	}
	if got := atomic.LoadInt32(&firstHits); got != 1 {
		t.Errorf("first server hits = %d, want 1 (a refused redirect is not retried)", got)
	}
}

// TestRedirectCrossHostDropsAuthorization guards the net/http behaviour the
// shared client relies on. Distinct hostnames are required: net/http ignores
// the port, so two bare httptest URLs count as the same host.
func TestRedirectCrossHostDropsAuthorization(t *testing.T) {
	target := &redirectTarget{}
	second := httptest.NewServer(target)
	defer second.Close()

	var firstHits int32
	location := "http://b.test/"
	first := httptest.NewServer(redirectingTo(&location, &firstHits))
	defer first.Close()

	addrs := map[string]string{
		"a.test:80": mustHost(t, first.URL),
		"b.test:80": mustHost(t, second.URL),
	}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addrs[addr])
		},
	}
	defer transport.CloseIdleConnections()

	if err := getWithCredentials(t, sharedClientWith(transport), "http://a.test/"); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
	if got := target.header.Get("Authorization"); got != "" {
		t.Errorf("Authorization reached another host: %q", got)
	}
	t.Logf("forwarded cross-host: ChatGPT-Account-Id=%q x-xai-token-auth=%q",
		target.header.Get("ChatGPT-Account-Id"), target.header.Get("x-xai-token-auth"))
}

func mustHost(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse %q: %v", rawURL, err)
	}
	return u.Host
}

func TestRedirectSameHostStillFollows(t *testing.T) {
	tests := []struct {
		name                string
		firstTLS, secondTLS bool
	}{
		{name: "http to http"},
		{name: "https to https", firstTLS: true, secondTLS: true},
		{name: "http to https", secondTLS: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start := func(useTLS bool, h http.Handler) *httptest.Server {
				if useTLS {
					return httptest.NewTLSServer(h)
				}
				return httptest.NewServer(h)
			}
			target := &redirectTarget{}
			second := start(tt.secondTLS, target)
			defer second.Close()
			var firstHits int32
			location := second.URL
			first := start(tt.firstTLS, redirectingTo(&location, &firstHits))
			defer first.Close()

			transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
			defer transport.CloseIdleConnections()

			if err := getWithCredentials(t, sharedClientWith(transport), first.URL); err != nil {
				t.Fatalf("GetJSON: %v", err)
			}
			if got := target.header.Get("Authorization"); got != "Bearer secret-token" {
				t.Errorf("Authorization = %q, want it kept on a same-host redirect", got)
			}
		})
	}
}

func TestRedirectStopsAfterTen(t *testing.T) {
	noRetrySleep(t)
	var hits int32
	location := "/again"
	server := httptest.NewServer(redirectingTo(&location, &hits))
	defer server.Close()

	err := getWithCredentials(t, sharedClientWith(server.Client().Transport), server.URL)

	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Errorf("err = %v, want the 10 redirect cap", err)
	}
	if got := atomic.LoadInt32(&hits); got != 10 {
		t.Errorf("hits = %d, want 10", got)
	}
}
