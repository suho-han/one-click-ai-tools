package usage

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/suho-han/one-click-ai-tools/internal/feedback"
)

// TokenProvider describes the providers whose credentials oct can register.
type TokenProvider struct {
	Name string
	Env  string
}

func TokenProviders() []TokenProvider {
	return []TokenProvider{
		{"commandcode", "COMMAND_CODE_API_KEY"},
		{"copilot", "GITHUB_API_TOKEN / GITHUB_TOKEN"},
		{"deepseek", "DEEPSEEK_API_KEY"},
		{"grok", "GROK_OAUTH_TOKEN"},
		{"kimi", "KIMI_CODE_API_KEY"},
		{"minimax", "MINIMAX_CODING_API_KEY / MINIMAX_API_KEY"},
		{"openrouter", "OPENROUTER_API_KEY"},
		{"zai", "ZAI_API_KEY / ZHIPU_API_KEY / ANTHROPIC_AUTH_TOKEN"},
	}
}

func ProviderCredentialConfigPath(provider string) string {
	if provider == "copilot" {
		return "github_api_token"
	}
	return "provider_api_keys." + provider
}
func providerConfigKey(provider string) string {
	return strings.TrimSpace(viper.GetString(ProviderCredentialConfigPath(provider)))
}
func providerConfigSource(provider string) CredentialSource {
	return CredentialSource{Kind: CredentialKindConfig, Location: ProviderCredentialConfigPath(provider), Found: providerConfigKey(provider) != ""}
}
func resolveSimpleProviderKey(provider, env string) (string, string) {
	if key := providerConfigKey(provider); key != "" {
		return key, "config:" + provider
	}
	if key := os.Getenv(env); key != "" {
		return key, "env:" + env
	}
	return "", ""
}

// resolveTokenCredential shares the fetchers' exact resolution paths.
func resolveTokenCredential(ctx context.Context, provider string) (string, string) {
	key, source := resolveLocalTokenCredential(provider)
	if key == "" && provider == "copilot" {
		if token, err := commandOutput(ctx, 3*time.Second, "gh", "auth", "token"); err == nil && token != "" {
			return token, "cli:gh auth token"
		}
	}
	return key, source
}

// resolveLocalTokenCredential never starts a subprocess or makes a network request.
func resolveLocalTokenCredential(provider string) (string, string) {
	switch provider {
	case "commandcode":
		return resolveCommandCodeAPIKey()
	case "kimi":
		key, source, _ := resolveKimiToken()
		return key, source
	case "zai":
		key, _, source := resolveZaiCredential()
		return key, source
	case "deepseek":
		return resolveSimpleProviderKey(provider, "DEEPSEEK_API_KEY")
	case "openrouter":
		return resolveSimpleProviderKey(provider, "OPENROUTER_API_KEY")
	case "minimax":
		return resolveMinimaxToken()
	case "grok":
		return resolveGrokToken()
	case "copilot":
		if key := viper.GetString("github_api_token"); key != "" {
			return key, "config:copilot"
		}
		for _, env := range []string{"GITHUB_API_TOKEN", "GITHUB_TOKEN"} {
			if key := os.Getenv(env); key != "" {
				return key, "env:" + env
			}
		}
	}
	return "", ""
}

// maskProviderCredentials wraps the token providers' fetchers so that no result
// carries the credential they used: error bodies and transport messages can
// echo it, and results reach JSON output, snapshots and the menubar.
func maskProviderCredentials(list []Provider) []Provider {
	token := make(map[string]bool)
	for _, p := range TokenProviders() {
		token[p.Name] = true
	}
	for i := range list {
		name, fetch, fetchForAccount := list[i].Name, list[i].Fetch, list[i].FetchForAccount
		if !token[name] {
			// These sign in through a CLI, so the exact secret is unknown here:
			// redact by shape instead.
			list[i].Fetch = redactedFetch(fetch)
			if fetchForAccount != nil {
				list[i].FetchForAccount = func(ctx context.Context, account Account) UsageResult {
					return redactResult(fetchForAccount(ctx, account))
				}
			}
			continue
		}
		list[i].Fetch = func(ctx context.Context) UsageResult {
			return fetchMasked(ctx, fetch, func() string {
				key, _ := resolveLocalTokenCredential(name)
				return key
			})
		}
		if fetchForAccount == nil {
			continue
		}
		list[i].FetchForAccount = func(ctx context.Context, account Account) UsageResult {
			return fetchMasked(ctx, func(ctx context.Context) UsageResult { return fetchForAccount(ctx, account) }, func() string {
				return accountTokenCredential(name, account.Home)
			})
		}
	}
	return list
}

func redactedFetch(fetch func(context.Context) UsageResult) func(context.Context) UsageResult {
	return func(ctx context.Context) UsageResult { return redactResult(fetch(ctx)) }
}

var secretRedactor = feedback.NewRedactor("")

func redactResult(result UsageResult) UsageResult {
	result.Message = secretRedactor.Redact(result.Message)
	result.SourceDetail = secretRedactor.Redact(result.SourceDetail)
	result.Plan = secretRedactor.Redact(result.Plan)
	return result
}

// accountTokenCredential mirrors the key resolution of an account row's fetcher.
func accountTokenCredential(provider, home string) string {
	var key string
	switch provider {
	case "kimi":
		key, _, _ = resolveKimiTokenForHome(home)
	case "grok":
		key, _ = resolveGrokTokenForHome(home)
	}
	return key
}

// fetchMasked resolves the credential on both sides of the fetch, so one that
// is rotated while the request is in flight is still masked.
func fetchMasked(ctx context.Context, fetch func(context.Context) UsageResult, credential func() string) UsageResult {
	before := credential()
	result := fetch(ctx)
	for _, key := range []string{before, credential()} {
		// Header values are trimmed on the wire, so an echo may be too.
		for _, value := range []string{key, strings.TrimSpace(key)} {
			result.Message = redactCredentialMessage(result.Message, value)
			result.SourceDetail = redactCredentialMessage(result.SourceDetail, value)
			result.Plan = redactCredentialMessage(result.Plan, value)
		}
	}
	return result
}

// MaskCredential exposes at most four trailing characters of long credentials.
func MaskCredential(key string) string {
	r := []rune(key)
	if len(r) <= 8 {
		return "****"
	}
	return "****" + string(r[len(r)-4:])
}

type TokenCredentialSummary struct {
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	MaskedKey string `json:"masked_key"`
	Env       string `json:"env"`
}

func ListTokenCredentials(ctx context.Context) []TokenCredentialSummary {
	return listTokenCredentials(func(provider string) (string, string) { return resolveTokenCredential(ctx, provider) })
}

// ListLocalTokenCredentials is suitable for picker rebuilds: config, env and files only.
// Copilot CLI authentication is checked by the explicit connection test instead.
func ListLocalTokenCredentials() []TokenCredentialSummary {
	return listTokenCredentials(resolveLocalTokenCredential)
}

func listTokenCredentials(resolve func(string) (string, string)) []TokenCredentialSummary {
	rows := make([]TokenCredentialSummary, 0, 8)
	for _, p := range TokenProviders() {
		key, source := resolve(p.Name)
		row := TokenCredentialSummary{Provider: p.Name, Status: "missing", Source: source, Env: p.Env}
		if key != "" {
			row.Status = "ok"
			row.MaskedKey = MaskCredential(key)
		}
		rows = append(rows, row)
	}
	return rows
}

type CredentialTestResult struct {
	Provider  string `json:"provider"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	Source    string `json:"source"`
	Message   string `json:"message"`
}

// TestTokenCredential calls the direct fetcher, bypassing GetUsage and its
// history/notification/telemetry side effects entirely.
func TestTokenCredential(ctx context.Context, provider string) CredentialTestResult {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	start := time.Now()
	out := CredentialTestResult{Provider: provider, Status: "unsupported", Message: "no network probe available"}
	for _, p := range TokenProviders() {
		if p.Name == provider {
			key, source := resolveTokenCredential(ctx, provider)
			out.Source = source
			if key == "" {
				out.Status = "fail"
				out.Message = "credential missing"
				break
			}
			fetch := providerFetchers[provider]
			if fetch == nil {
				break
			}
			result := fetch(ctx)
			out.Status = "fail"
			if result.Status == "ok" && ctx.Err() == nil {
				out.Status = "ok"
			}
			out.Message = result.Message
			// Error bodies and transport messages can echo the credential.
			out.Message = redactCredentialMessage(out.Message, key)
			if ctx.Err() != nil {
				out.Message = "connection test timed out or canceled"
			}
			break
		}
	}
	out.LatencyMS = time.Since(start).Milliseconds()
	return out
}

// minCutCredentialPrefix is the shortest cut-off credential that is masked;
// shorter prefixes would also match ordinary text.
const minCutCredentialPrefix = 6

// truncationMarker is what netclient appends to a shortened response body.
const truncationMarker = "..."

func redactCredentialMessage(message, key string) string {
	if key == "" {
		return message
	}
	encoded, _ := json.Marshal(key)
	forms := []string{key, url.QueryEscape(key), url.PathEscape(key), string(encoded[1 : len(encoded)-1])}
	for _, value := range forms {
		message = strings.ReplaceAll(message, value, "[redacted]")
	}
	// A body truncated before it got here can hold only the start of the key,
	// right before the marker or at the very end. Longest prefix goes first.
	for _, value := range forms {
		// A prefix longer than the message cannot be in it. Keys can be several
		// kilobytes long, and this runs on every fetch.
		for n := min(len(value)-1, len(message)); n >= minCutCredentialPrefix; n-- {
			prefix := value[:n]
			message = strings.ReplaceAll(message, prefix+truncationMarker, "[redacted]"+truncationMarker)
			if strings.HasSuffix(message, prefix) {
				message = strings.TrimSuffix(message, prefix) + "[redacted]"
			}
		}
	}
	return message
}
