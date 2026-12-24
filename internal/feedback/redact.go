package feedback

import (
	"regexp"
	"strings"
)

// Redactor masks values that commonly leak into logs: the home directory and
// user names inside paths, e-mail addresses, and credential-shaped tokens.
// It is best-effort; the user still reviews the bundle before it is sent.
type Redactor struct {
	home string
}

func NewRedactor(home string) *Redactor { return &Redactor{home: home} }

const uuidPattern = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// cookieHeader is an unquoted "Cookie:" or "Set-Cookie:" name. A quoted JSON
// key is left to the delimited forms, so a null value cannot eat its line.
const cookieHeader = `cookie[ \t]*:[ \t]*`

// cookieKey also allows "=", for values that are clearly delimited.
const cookieKey = `cookie(?:\\?["'])?[ \t]*[:=][ \t]*`

// Account, organization and user objects, and the UUID fields inside them.
// Only flat objects: matching stops at the first nested brace.
var (
	identityObject = regexp.MustCompile(`(?i)(?:account|organi[sz]ation|org|user)\\?"\s*:\s*\{[^{}]*`)
	identityUUID   = regexp.MustCompile(`(?i)(\\?"(?:uu)?id\\?"\s*:\s*\\?")` + uuidPattern)
)

var redactRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// Cookie values go whole, because cookies are joined in too many ways to
	// follow one by one. These run before the key=value rule, which would
	// otherwise cut the value at its first ";". In order: a [list], then
	// values in \"escaped\", "double" and 'single' quotes, then a bare header
	// value, which runs to the end of the line or to the quote that closes an
	// enclosing string. A finished "<redacted>" is skipped unless more cookies
	// trail it, so a second pass changes nothing.
	{regexp.MustCompile(`(?i)(` + cookieKey + `)\[(?:"(?:[^"\\\r\n]|\\.)*"|[^\]"\r\n])+\]?`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)(` + cookieKey + `\\")(?:\\\\\\"|\\[^"\r\n]|[^"\\\r\n])+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)(` + cookieKey + `")(?:[^"\\\r\n]|\\.)+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)(` + cookieKey + `')[^'\r\n]+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)(` + cookieHeader + `)(?:<redacted>[;,]|[^\s"'\[\\<])(?:=\\?"[^"\\,{}\s]*\\?"|\\[^"\r\n]|[^"\\\r\n])*`), `${1}<redacted>`},
	// key=value / key: value pairs whose key names a secret.
	{regexp.MustCompile(`(?i)\b((?:[a-z0-9_]*_)?(?:api[_-]?key|access[_-]?token|refresh[_-]?token|auth[_-]?token|session[_-]?token|id[_-]?token|token|client[_-]?secret|secret|password|passwd|session[_-]?key)(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?)(?:\\[^"'\s]|[^\s"',;\\])+`), `${1}<redacted>`},
	// The same for cookie, without crossing a newline after an empty header.
	{regexp.MustCompile(`(?i)\b((?:[a-z0-9_]*_)?cookie(?:\\?["'])?[ \t]*[:=][ \t]*(?:\\?["'])?)(?:\\[^"'\s]|[^\s"',;\\])+`), `${1}<redacted>`},
	// That stops at ";": swallow the rest of a cookie=... list too.
	// Only name=value pairs and cookie flags, so following prose survives.
	{regexp.MustCompile(`(?i)(cookie["']?\s*[:=]\s*["']?<redacted>)(?:"[^"\s;,:{}]+")?(?:;[ \t]*(?:[^\s"',;=]+=(?:"[^"\s;,{}]*"|[^\s"',;]*)|secure\b|httponly\b|partitioned\b))*`), `${1}`},
	{regexp.MustCompile(`(?i)\b(authorization(?:\\?["'])?\s*[:=]\s*(?:\\?["'])?)(?:bearer|basic|token)?\s*(?:\\[^"'\s]|[^\s"',;\\])+`), `${1}<redacted>`},
	{regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]{8,}`), `${1} <redacted>`},
	// Provider-specific token shapes.
	{regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`), `<redacted-key>`},
	{regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`), `<redacted-key>`},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{30,}`), `<redacted-key>`},
	{regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`), `<redacted-key>`},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), `<redacted-jwt>`},
	// Needs a 20+ alphanumeric run first, so names such as xai-grok-cli survive.
	{regexp.MustCompile(`\bxai-[A-Za-z0-9]{20,}[A-Za-z0-9_-]*`), `<redacted-key>`},
	{regexp.MustCompile(`\bya29\.(?:[A-Za-z0-9_-]+\.)*[A-Za-z0-9_-]{16,}`), `<redacted-key>`},
	// A quoted JSON field named exactly "key" (auth files), possibly escaped
	// inside a log string. Runs after the shapes above to keep their
	// placeholders; short values such as key names are left alone.
	{regexp.MustCompile(`(?i)(\\?"key\\?"\s*:\s*\\?")[^"\\\s<][^"\\\s]{7,}`), `${1}<redacted>`},
	// UUIDs only where the key or URL segment names an account, organization
	// or user; request and invocation IDs stay.
	{regexp.MustCompile(`(?i)((?:(?:account|organi[sz]ation|org|user)(?:[_-]?(?:uu)?id)?(?:\\?["'])?\s*[:=]\s*\[?(?:\\?["'])?|/(?:accounts|organizations|orgs|users)/))` + uuidPattern), `${1}<redacted>`},
	// E-mail addresses (account labels, git identities).
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), `<email>`},
	// User names inside home-directory paths on every platform.
	{regexp.MustCompile(`(?i)([/\\](?:Users|home)[/\\])[^/\\\s"':]+`), `${1}<user>`},
}

// Redact returns text with sensitive values masked.
func (r *Redactor) Redact(text string) string {
	if r != nil && r.home != "" && len(r.home) > 1 {
		text = strings.ReplaceAll(text, r.home, "~")
		if alt := strings.ReplaceAll(r.home, `\`, `/`); alt != r.home {
			text = strings.ReplaceAll(text, alt, "~")
		}
		if alt := strings.ReplaceAll(r.home, `\`, `\\`); alt != r.home {
			text = strings.ReplaceAll(text, alt, "~")
		}
	}
	for _, rule := range redactRules {
		text = rule.re.ReplaceAllString(text, rule.repl)
	}
	text = identityObject.ReplaceAllStringFunc(text, func(object string) string {
		return identityUUID.ReplaceAllString(object, `${1}<redacted>`)
	})
	return text
}
