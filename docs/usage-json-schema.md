# `oct usage --json` — Output Contract

[한국어](usage-json-schema.ko.md)

This document is the stable contract for the JSON emitted by `oct usage --json`.
It exists because scriptability is a stated differentiator: tools that parse
this output (CI checks, status bars, cron jobs) should be able to upgrade `oct`
without breakage.

**Contract version:** as of v0.1.6-beta.3 (2026-09-18). Additive only since:
`history` was added 2026-11-12, `history.activity_24h` 2026-12-22.

**Changed 2026-12-25:** a provider without a measurement (not signed in, no
local logs, no window reported) now has `used: "n/a"`, `status: "warn"` and no
`buckets`. It used to report `used: "0"`, in some cases with `status: "ok"`.
A fetch that timed out carries the same `provider` value as a finished one
(`claude-code`, `antigravity`) and `used: "n/a"`.

## Stability promise

Guaranteed:

- Field names, JSON types, and the presence rules below (required vs optional).
- The three-value `status` vocabulary: `ok`, `warn`, `error`.
- Additive evolution only: new providers, new optional fields, and new
  `buckets` / `bucket_resets` keys may appear at any time.

Not guaranteed (treat as best-effort input):

- The set of `buckets` keys for any given provider (a provider may add a
  window, or report fewer windows on a given run).
- Which providers appear in `results` (driven by the user's `enabled_tools` /
  `agent_order` config).

Breaking changes (removing or renaming a field, changing a type) will be
documented in the release notes of the version that makes them.

## Top-level shape

```json
{
  "summary": { "total": 5, "ok": 5, "warn": 0, "error": 0 },
  "results": [ { … }, … ]
}
```

- `summary.total` equals `len(results)`.
- `summary.ok` / `warn` / `error` partition `total`.
- `results` is always present; it is empty (not `null`) when no enabled
  provider produced a result.

### `summary` counting rule

A result counts as `ok` only when its `status` is `ok` **and** it carries real
data: an empty or `n/a` `used` value, or a message signalling missing/partial
data, downgrades the summary bucket to `warn` even when `status` is `ok`.
Consumers wanting the fine-grained view should read `results[].status`
directly and treat message heuristics as internal.

## `results[]` fields

| Field | Type | Presence | Meaning |
| --- | --- | --- | --- |
| `provider` | string | always | Canonical provider id (e.g. `claude-code`, `codex`, `antigravity`). Stable across versions. |
| `plan` | string | optional | Subscription plan name as reported by the provider (e.g. `pro`, `prolite`). |
| `plan_source` | string | optional | Where the plan was detected from (diagnostic aid, free-form text). |
| `status` | string | always | `ok`, `warn`, or `error`. `warn` = fetched with caveats (partial data, fallback path, credentials about to fail); `error` = no usable data. |
| `auth_required` | boolean | optional | `true` for an expired or rejected CLI-managed session, including while cached usage is available. May be absent for API keys, rate limits and transient network errors. |
| `can_reconnect` | boolean | optional | `true` when macOS can resolve the interactive login command for this row. Computed locally at JSON output time. Show **Re-auth** only when both this field and `auth_required` are true. The original `status` remains unchanged. |
| `used` | string | always | Usage value as a **decimal string** (not a number), e.g. `"42.5"`. Empty string or `"n/a"` when no data. String-on-purpose: it preserves provider formatting and distinguishes `0` from unknown. |
| `unit` | string | always | `percent`, `requests`, `sessions`, `msgs`, `AIC` (Copilot), or `USD`. New units may be added. |
| `buckets` | map[string]string | optional | Per-window values, same string convention as `used`. Window keys seen today: `5h`, `7d`, `1m`; each provider emits its own subset. |
| `bucket_resets` | map[string]string | optional | Per-window reset timestamps. **Format is currently provider-dependent**: RFC 3339 (e.g. `2026-09-26T08:00:00+09:00`) for some providers, unix-epoch-seconds-as-string (e.g. `1790412359`) for others. Do not assume one format; normalize by checking the first character for `[0-9]`. |
| `reset_credits` | integer | optional | Unexpired reset credits reported by Codex or Claude. `0` means no credits in the reported inventory; omitted means the count is unavailable. Check `reset_credits_cached_at` before treating the count as live. |
| `reset_credit_target` | string | optional | Opaque Codex credential fingerprint used to bind a reset confirmation to a usage snapshot. Can change after login or token rotation; do not use as a permanent account identifier. |
| `reset_credit_details` | array | optional | Claude OAuth grants, each with `title`, `count` (remaining credits in that grant), optional model/window `scope`, and optional RFC 3339 `expires_at`. Codex details are listed by `oct usage reset-credit --provider codex[:account] --json`. |
| `reset_credits_cached_at` | string | optional | RFC 3339 timestamp of the last successful Claude reset inventory check. Present only when the count comes from the local cache, not on a live confirmation. |
| `source_detail` | string | optional | Diagnostic detail about the credential/refresh state used for the fetch. Free-form; not a stable vocabulary. |
| `message` | string | optional | Full human-readable diagnostic note. Table and other display renderers may shorten it for layout, but JSON output keeps the complete message. Not a stable vocabulary — parse at your own risk. |
| `history` | object | optional | Local burn-rate forecast for this provider: `{"burn_rate_per_hour": 1.8, "eta_at": "2026-11-12T15:04:05Z", "samples": 7, "activity_24h": 12.5}`. `burn_rate_per_hour` and `activity_24h` are always present when `history` is; `eta_at` is omitted when exhaustion is unknown or lands after the reported window reset. When fewer than two local samples exist within the last 6 hours there is no forecast: `history` is then present with `burn_rate_per_hour: 0` and `samples: 0` if there was activity in the last 24 hours, and omitted otherwise. Also omitted when the run used `--no-trend`. Derived only from local history (`~/.oct/state/usage-history.jsonl`), never from provider data. `activity_24h` is the number of percentage points the weekly window (`7d`, else the busiest `… 7d` window, else the busiest named window) rose over the last 24 hours, summed across resets; local history is capped by lines, so it may cover less than 24 hours. |

Fields marked optional are omitted (Go `omitempty`) when empty; never rely on
them being present with an empty value.

## Example (trimmed)

```json
{
  "summary": { "total": 2, "ok": 2, "warn": 0, "error": 0 },
  "results": [
    {
      "provider": "codex",
      "plan": "prolite",
      "plan_source": "codex backend wham/usage",
      "status": "ok",
      "used": "0.0",
      "unit": "percent",
      "buckets": { "7d": "0.0" },
      "bucket_resets": { "7d": "1790412359" },
      "message": "Usage fetched from Codex backend API (weekly …)"
    },
    {
      "provider": "claude-code",
      "plan": "pro",
      "plan_source": "keychain subscriptionType",
      "status": "ok",
      "used": "0.0",
      "unit": "percent",
      "buckets": { "5h": "0.0", "7d": "0.0" },
      "bucket_resets": { "7d": "2026-09-26T08:00:00+09:00" },
      "source_detail": "token_expired=true;can_refresh=true",
      "message": "Usage parsed from claude --print /usage (oaut…"
    }
  ]
}
```

## Streaming (`--watch`, added 2026-12-17)

`oct usage --json --watch [--interval 60s]` keeps one process alive and emits
one compact single-line JSON document per refresh on stdout (NDJSON), using the
same payload shape as above. The first snapshot is emitted immediately; further
snapshots follow the `--interval` ticker (0 disables it) and each `refresh`
line written to stdin. The stream exits cleanly when stdin reaches EOF or the
process is cancelled. Non-JSON diagnostics go to stderr, never stdout. Alerts
are evaluated inside the watch loop at most every 5 minutes unless
`--no-alerts` is passed.

## Recommended consumer practice

- Ignore unknown fields; they may appear without a release note.
- Treat missing optional fields as absent, not as empty strings.
- Parse `used` / bucket values with a lenient decimal parser; compare only
  values with the same `unit`.
- When rendering reset countdowns, accept both RFC 3339 and epoch-seconds
  strings (see `bucket_resets` above).

## Related docs

- [usage.md](../context/usage.md): command reference for `oct usage` (flags, env vars, mock endpoints for testing)
- [roadmap_2026-09-12.md](../context/roadmap_2026-09-12.md): this doc closes the P1 item "Document `usage --json` schema as a stable contract"
- source of truth: `PrintJSON` in `internal/usage/usage.go` — when changing the payload shape, update that function and this document (both languages) together
