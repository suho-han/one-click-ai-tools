package netclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ErrUnauthorized lets callers distinguish rejected credentials from an
// unrelated failure whose response body happens to mention a 401.
var ErrUnauthorized = errors.New("HTTP 401")

type Client struct {
	HTTPClient *http.Client
	MaxRetries int
}

var DefaultClient = &Client{
	HTTPClient: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: checkRedirect,
	},
	MaxRetries: 3,
}

// maxRedirects matches net/http's default cap, which a custom CheckRedirect
// replaces.
const maxRedirects = 10

// checkRedirect refuses an https to http redirect: net/http keeps the
// Authorization header when the host is unchanged, which would send it in
// cleartext. Redirects to an unrelated host need no handling here: net/http
// drops Authorization itself, and no provider puts a secret in another header.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme == "http" {
		return errors.New("refused redirect from https to http")
	}
	return nil
}

// retrySleep waits out the backoff but aborts on ctx cancellation so a
// canceled/deadline-exceeded request does not linger in a sleep.
var retrySleep = func(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) DoWithRetry(req *http.Request) (*http.Response, error) {
	var resp *http.Response
	var err error

	for i := 0; i <= c.MaxRetries; i++ {
		// Honor cancellation/deadline before starting another attempt.
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr
		}

		// If it's a retry, we need to reset the request body if it exists
		if i > 0 && req.Body != nil {
			if getBody := req.GetBody; getBody != nil {
				// NewRequest captures bytes/buffer/string bodies here, so the
				// standard POST fetchers can retry transparently.
				body, bodyErr := getBody()
				if bodyErr != nil {
					return nil, fmt.Errorf("cannot retry request: %w", bodyErr)
				}
				req.Body = body
			} else if seeker, ok := req.Body.(io.Seeker); ok {
				if _, seekErr := seeker.Seek(0, io.SeekStart); seekErr != nil {
					return nil, fmt.Errorf("cannot retry request: %w", seekErr)
				}
			} else {
				// Retrying with a partially-consumed body would silently
				// re-send truncated content; fail loudly instead.
				return nil, fmt.Errorf("cannot retry request: body does not support seeking")
			}
		}

		resp, err = c.HTTPClient.Do(req)

		if !c.shouldRetry(resp, err) || i == c.MaxRetries {
			return resp, err
		}

		// Close response body before retrying
		if resp != nil {
			resp.Body.Close()
		}

		// Exponential backoff: 1s, 2s, 4s... A 429 that carries Retry-After
		// (the only 429 shape that retries at all) waits exactly as long as
		// the endpoint asked instead of following the exponential schedule.
		backoff := time.Duration(math.Pow(2, float64(i))) * time.Second
		if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
			if wait, ok := retryAfterDelay(resp); ok {
				backoff = wait
			}
		}
		if sleepErr := retrySleep(req.Context(), backoff); sleepErr != nil {
			return nil, sleepErr
		}
	}

	return resp, err
}

func (c *Client) shouldRetry(resp *http.Response, err error) bool {
	if err != nil {
		// Retry timeouts only. net.Error.Temporary() is deprecated and
		// unreliable; every other transport error surfaces to the caller
		// (netclient's own 30s client timeout is a Timeout error, so the
		// slow-network case still retries).
		var netErr net.Error
		return errors.As(err, &netErr) && netErr.Timeout()
	}

	if resp != nil {
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			// Retry a rate limit only when the endpoint dictates the wait:
			// blind fixed backoff against a rate-limited endpoint extends the
			// limit, and callers like the Claude usage fetcher run their own
			// persistent backoff that needs the 429 surfaced immediately.
			_, ok := retryAfterDelay(resp)
			return ok
		case http.StatusInternalServerError,
			http.StatusBadGateway,
			http.StatusServiceUnavailable,
			http.StatusGatewayTimeout:
			return true
		}
	}

	return false
}

// maxRetryAfterDelay bounds how long a 429's Retry-After may make one call
// sleep. Longer waits surface to the caller instead of parking a CLI run.
const maxRetryAfterDelay = time.Minute

// retryAfterDelay parses a 429 Retry-After header — delay-seconds or an
// HTTP-date. ok is false when the header is absent, unparseable, non-positive,
// or beyond maxRetryAfterDelay, in which case the response is not retried.
func retryAfterDelay(resp *http.Response) (time.Duration, bool) {
	if resp == nil {
		return 0, false
	}
	value := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		d := time.Duration(seconds) * time.Second
		return d, d > 0 && d <= maxRetryAfterDelay
	}
	if when, err := http.ParseTime(value); err == nil {
		d := time.Until(when)
		return d, d > 0 && d <= maxRetryAfterDelay
	}
	return 0, false
}

// GetJSON GETs url with the supplied headers and decodes the 200 body into
// v. It applies the client's retry policy, honors ctx cancellation and the
// per-attempt timeout, and returns a descriptive error for any non-200
// response (truncated body excerpt included).
func (c *Client) GetJSON(ctx context.Context, url string, headers map[string]string, v any) error {
	_, err := c.fetchJSON(ctx, http.MethodGet, url, nil, headers, v)
	return err
}

// PostJSON POSTs body (usually a JSON document) with the supplied headers
// and decodes the 200 response into v, with the same retry and error
// discipline as GetJSON.
func (c *Client) PostJSON(ctx context.Context, url string, headers map[string]string, body []byte, v any) error {
	_, err := c.fetchJSON(ctx, http.MethodPost, url, body, headers, v)
	return err
}

// PostJSONRaw behaves like PostJSON and additionally returns the raw 200
// response body, for callers that need a second look at it (envelope
// fallbacks).
func (c *Client) PostJSONRaw(ctx context.Context, url string, headers map[string]string, body []byte, v any) ([]byte, error) {
	return c.fetchJSON(ctx, http.MethodPost, url, body, headers, v)
}

func (c *Client) fetchJSON(ctx context.Context, method, url string, body []byte, headers map[string]string, v any) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := c.DoWithRetry(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONBody))
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateBody(string(raw), 160))
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	return raw, nil
}

// maxJSONBody caps how much of a GetJSON response body is read into memory;
// it matches the usage fetchers' readAllCapped cap. A misbehaving endpoint or
// proxy can otherwise stream unbounded data within the request timeout.
const maxJSONBody = 2 << 20

func truncateBody(s string, max int) string {
	// Drop control characters (newlines, ANSI escapes, NULs): the excerpt
	// lands in user-visible error strings and notifications, and the remote
	// endpoint must not be able to shape that output.
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) <= max {
		return s
	}
	// Cut on a rune boundary so multi-byte text stays valid UTF-8.
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "..."
}

func FormatError(resp *http.Response, err error) string {
	if err != nil {
		if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
			return "Network timeout: Connection is unstable. Please check your internet."
		}
		return fmt.Sprintf("Network error: %v", err)
	}

	if resp == nil {
		return "Unknown network error"
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return "Invalid API Token (HTTP 401): Please check your credentials using 'oct config'."
	case http.StatusForbidden:
		return "Access Forbidden (HTTP 403): You don't have permission for this API. Check your plan."
	case http.StatusTooManyRequests:
		return "Rate Limited (HTTP 429): Too many requests. Please wait a moment."
	case http.StatusInternalServerError:
		return "Server Error (HTTP 500): The provider's server is having issues."
	default:
		return fmt.Sprintf("API Error (HTTP %d)", resp.StatusCode)
	}
}
