package feedback

import (
	"strings"
	"testing"
)

// All values below are obviously fake; none is a live credential.
func TestRedactCredentialShapes(t *testing.T) {
	const id = "00000000-1111-2222-3333-444444444444"
	for _, tc := range []struct {
		name, in, want string
	}{
		{"bare key", `{"type":"api","key":"FAKEFAKEFAKE0001"}`, `{"type":"api","key":"<redacted>"}`},
		{"bare key spaced", `{"key" : "FAKEFAKEFAKE0001", "n":1}`, `{"key" : "<redacted>", "n":1}`},
		{"bare key escaped", `{"body":"{\"key\":\"FAKEFAKEFAKE0001\"}"}`, `{"body":"{\"key\":\"<redacted>\"}"}`},
		{"clientSecret", `{"clientSecret":"FAKEFAKE0002"}`, `{"clientSecret":"<redacted>"}`},
		{"sessionToken", `sessionToken=FAKEFAKE0003`, `sessionToken=<redacted>`},
		{"idToken", `{"idToken": "FAKEFAKE0004"}`, `{"idToken": "<redacted>"}`},
		{"xai key", `rejected xai-FAKEFAKEFAKEFAKEFAKE0005.`, `rejected <redacted-key>.`},
		{"xai key with tail", `xai-FAKEFAKEFAKEFAKEFAKE0005_TAIL-TAIL`, `<redacted-key>`},
		{"google access token", `rejected ya29.FAKEFAKE-FAKE_FAKE0006.`, `rejected <redacted-key>.`},
		{"google access token dotted", `got ya29.c.FAKEFAKEFAKEFAKE0006`, `got <redacted-key>`},
		{"cookie header", `Cookie: a=FAKE1; session=FAKE0007; c=FAKE2`, `Cookie: <redacted>`},
		{"set-cookie header", `Set-Cookie: sid=FAKE1; Path=/; Secure; HttpOnly; x=FAKE2`, `Set-Cookie: <redacted>`},
		{"cookie quoted values", `cookie: a="FAKE1"; b="FAKE2"`, `cookie: <redacted>`},
		{"cookie single quoted value", `Cookie: a="FAKE1"`, `Cookie: <redacted>`},
		{"cookie json neighbours", `{"cookie":"FAKE1","path":"/x","n":""}`, `{"cookie":"<redacted>","path":"/x","n":""}`},
		{"cookie in json", `{"error":"Cookie: a=FAKE1; b=FAKE2","duration":5}`, `{"error":"Cookie: <redacted>","duration":5}`},
		{"account_id", `{"account_id":"` + id + `"}`, `{"account_id":"<redacted>"}`},
		{"account header", `ChatGPT-Account-Id: ` + id, `ChatGPT-Account-Id: <redacted>`},
		{"header map", `Chatgpt-Account-Id:[` + id + `]`, `Chatgpt-Account-Id:[<redacted>]`},
		{"userId", `userId=` + id + ` status=401`, `userId=<redacted> status=401`},
		{"orgId query", `GET /usage?orgId=` + id + `&x=1`, `GET /usage?orgId=<redacted>&x=1`},
		{"organization_uuid", `organization_uuid: ` + id, `organization_uuid: <redacted>`},
		{"nested org id", `{"org":{"id":"` + id + `"}}`, `{"org":{"id":"<redacted>"}}`},
		{"organization url", `GET https://x.test/api/organizations/` + id + `/usage`, `GET https://x.test/api/organizations/<redacted>/usage`},
		{"escaped account id", `{\"accountId\":\"` + id + `\"}`, `{\"accountId\":\"<redacted>\"}`},

		// Named secrets inside JSON that was escaped into a log string.
		{"escaped clientSecret", `{"body":"{\"clientSecret\":\"FAKEFAKE0008\"}"}`, `{"body":"{\"clientSecret\":\"<redacted>\"}"}`},
		{"escaped access_token", `{"body":"{\"access_token\":\"FAKEFAKE0008\"}"}`, `{"body":"{\"access_token\":\"<redacted>\"}"}`},
		{"escaped sessionToken", `{"body":"{\"sessionToken\":\"FAKEFAKE0008\"}"}`, `{"body":"{\"sessionToken\":\"<redacted>\"}"}`},
		{"escaped basic authorization", `{"body":"{\"authorization\":\"Basic FAKEFAKE0010\"}"}`, `{"body":"{\"authorization\":\"<redacted>\"}"}`},
		{"escaped bearer authorization", `{"body":"{\"Authorization\":\"Bearer FAKEFAKE0011\"}"}`, `{"body":"{\"Authorization\":\"<redacted>\"}"}`},
		{"cookie escaped json", `{"body":"{\"cookie\":\"a=FAKE1; b=FAKE2\"}"}`, `{"body":"{\"cookie\":\"<redacted>\"}"}`},
		{"cookie escaped inner quotes", `{"body":"{\"cookie\":\"a=\\\"FAKE1\\\"; b=FAKE2\"}"}`, `{"body":"{\"cookie\":\"<redacted>\"}"}`},

		// The whole cookie header value goes, however the cookies are joined.
		{"cookie after comma", `Set-Cookie: a=1; Path=/, session=FAKE9`, `Set-Cookie: <redacted>`},
		{"cookie header dump", `Set-Cookie:[a=1; Path=/ session=FAKE9]`, `Set-Cookie:<redacted>`},
		{"cookie after bare word", `Cookie: a=1; bare; session=FAKE9`, `Cookie: <redacted>`},
		{"cookie map dump", `map[Set-Cookie:[a=1 session=FAKE9] Server:[x]]`, `map[Set-Cookie:<redacted> Server:[x]]`},
		{"cookie json array", `{"Set-Cookie":["a=FAKE1","session=FAKE9"],"n":1}`, `{"Set-Cookie":<redacted>,"n":1}`},
		{"cookie quoted header", `cookie="a=FAKE1, session=FAKE9" status=401`, `cookie="<redacted>" status=401`},
		{"cookie stops at newline", "Cookie: a=FAKE1; b=FAKE2\nnext line stays", "Cookie: <redacted>\nnext line stays"},
		{"cookie partly redacted", `Cookie: <redacted>; bare; session=FAKE9`, `Cookie: <redacted>`},
		{"cookie null field", `{"cookie":null,"n":1}`, `{"cookie":<redacted>,"n":1}`},
		{"line after cookie", "Set-Cookie: a=FAKE1\r\nstatus: 401", "Set-Cookie: <redacted>\r\nstatus: 401"},
		{"cookie empty header", "Cookie:\nnext line stays", ""},
		{"cookie mentioned in prose", `the cookie jar was empty, retrying; status=401`, ""},

		// Any id/uuid field of a flat account, organization or user object.
		{"account uuid not first", `"account":{"name":"n","uuid":"` + id + `"}`, `"account":{"name":"n","uuid":"<redacted>"}`},
		{"user id and uuid", `{"user":{"n":1,"id":"` + id + `","uuid":"` + id + `"}}`, `{"user":{"n":1,"id":"<redacted>","uuid":"<redacted>"}}`},
		{"escaped org object", `{\"organization\":{\"name\":\"n\",\"uuid\":\"` + id + `\"}}`, `{\"organization\":{\"name\":\"n\",\"uuid\":\"<redacted>\"}}`},
		{"ids outside account object", `{"account":{"name":"n"},"request":{"id":"` + id + `"},"invocation_id":"` + id + `"}`, ""},

		// Existing placeholders must not change when a new rule also applies.
		{"provider key under bare key", `{"key":"sk-FAKEFAKEFAKEFAKE0000"}`, `{"key":"<redacted-key>"}`},

		// Ordinary text that must survive.
		{"prose key", `the key: value pair is missing; press any key`, ""},
		{"unquoted key", `sort key=modified_time`, ""},
		{"short json key", `{"key":"enter"}`, ""},
		{"xai names", `xai-sdk 1.2.3 header xai-grok-cli model xai-grok-code-fast-preview-latest`, ""},
		{"version string", `oct 0.1.12-beta.3 (ya29.1)`, ""},
		{"file path", `open ~/keys/session-token/config.yaml: no such file`, ""},
		{"token counts", `max_tokens=4096 "total_tokens": 1234 idTokens: 2`, ""},
		{"cookie prose", `cookie=FAKE1; retrying in 5s`, `cookie=<redacted>; retrying in 5s`},
		{"request uuids", `request_id=` + id + ` invocation_id: ` + id + ` {"id":"` + id + `"} run ` + id, ""},
		{"non-uuid account", `userId=42 accounts/list`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want
			if want == "" {
				want = tc.in
			}
			r := NewRedactor("")
			got := r.Redact(tc.in)
			if got != want {
				t.Errorf("Redact(%q)\n got %q\nwant %q", tc.in, got, want)
			}
			// Run-log entries are redacted on write and again when bundled.
			if again := r.Redact(got); again != got {
				t.Errorf("not idempotent: %q then %q", got, again)
			}
			if strings.HasPrefix(tc.name, "cookie") && strings.Contains(got, "FAKE") {
				t.Errorf("cookie value leaked: %q", got)
			}
		})
	}
}
