# `oct usage --json` 출력 규격

[English](usage-json-schema.md) · [← README](README.ko.md)

`oct usage --json`이 내보내는 JSON의 안정 규격입니다. 이 출력을 읽는 도구(CI 검사, 상태 표시줄, cron 작업)가 `oct`를 업그레이드해도 깨지지 않게 하려고 정리했습니다. 이 문서와 영문 문서가 다르면 영문 문서를 따릅니다.

**규격 버전:** v0.1.6-beta.3(2026-09-18) 기준입니다. 이후에는 추가만 있었습니다. `history`는 2026-11-12, `history.activity_24h`는 2026-12-22에 추가됐습니다.

**2026-12-25 변경:** 측정값이 없는 프로바이더(로그인하지 않음, 로컬 로그 없음, 보고된 구간 없음)는 이제 `used: "n/a"`, `status: "warn"`이고 `buckets`가 없습니다. 전에는 `used: "0"`이었고, `status: "ok"`인 경우도 있었습니다. 시간이 초과된 조회도 끝난 조회와 같은 `provider` 값(`claude-code`, `antigravity`)을 쓰며 `used: "n/a"`입니다.

## 안정성 약속

보장하는 것:

- 필드 이름, JSON 타입, 아래의 포함 규칙(필수 또는 선택).
- `status`의 세 가지 값: `ok`, `warn`, `error`.
- 추가만 하는 변경: 새 프로바이더, 새 선택 필드, 새 `buckets` / `bucket_resets` 키는 언제든 생길 수 있습니다.

보장하지 않는 것(참고용으로만 사용):

- 프로바이더별 `buckets` 키 구성(구간이 늘거나, 실행에 따라 더 적게 나올 수 있음).
- `results`에 나오는 프로바이더(사용자의 `enabled_tools` / `agent_order` 설정에 따름).

호환성을 깨는 변경(필드 삭제, 이름 변경, 타입 변경)은 해당 버전의 릴리스 노트에 적습니다.

## 최상위 구조

```json
{
  "summary": { "total": 5, "ok": 5, "warn": 0, "error": 0 },
  "results": [ { … }, … ]
}
```

- `summary.total`은 `len(results)`와 같습니다.
- `summary.ok` / `warn` / `error`를 더하면 `total`입니다.
- `results`는 항상 있습니다. 켜진 프로바이더 중 결과를 낸 것이 없으면 `null`이 아니라 빈 배열입니다.

### `summary` 집계 규칙

`status`가 `ok`이고 **실제 데이터가 있을 때만** `ok`로 셉니다. `used`가 비어 있거나 `n/a`이거나, 메시지가 데이터 누락이나 일부 누락을 알리면 `status`가 `ok`여도 `warn`으로 셉니다. 자세한 상태가 필요하면 `results[].status`를 직접 읽고, 메시지로 판단하는 방식은 내부 동작으로 여기세요.

## `results[]` 필드

| 필드 | 타입 | 포함 | 의미 |
| --- | --- | --- | --- |
| `provider` | string | 항상 | 표준 프로바이더 id(예: `claude-code`, `codex`, `antigravity`). 버전이 바뀌어도 유지됩니다. |
| `plan` | string | 선택 | 프로바이더가 알려준 구독 플랜 이름(예: `pro`, `prolite`). |
| `plan_source` | string | 선택 | 플랜을 알아낸 출처(진단용, 자유 형식). |
| `status` | string | 항상 | `ok`, `warn`, `error` 중 하나. `warn`은 주의할 점이 있는 조회(일부 데이터, 대체 경로, 곧 만료될 인증), `error`는 쓸 수 있는 데이터가 없음을 뜻합니다. |
| `auth_required` | boolean | 선택 | CLI가 관리하는 세션이 만료되거나 거부되면 `true`이며, 캐시된 사용량이 있을 때도 마찬가지입니다. API 키, 요청 제한, 일시적인 네트워크 오류에서는 없을 수 있습니다. |
| `can_reconnect` | boolean | 선택 | macOS에서 이 행의 대화형 로그인 명령을 찾을 수 있으면 `true`. JSON을 출력할 때 로컬에서 계산합니다. 이 필드와 `auth_required`가 모두 true일 때만 **Re-auth**를 표시하세요. 원래 `status`는 바뀌지 않습니다. |
| `used` | string | 항상 | 사용량. 숫자가 아니라 **십진수 문자열**입니다(예: `"42.5"`). 데이터가 없으면 빈 문자열이거나 `"n/a"`입니다. 프로바이더의 표기를 유지하고 `0`과 알 수 없음을 구분하려고 문자열을 씁니다. |
| `unit` | string | 항상 | `percent`, `requests`, `sessions`, `msgs`, `AIC`(Copilot), `USD`. 새 단위가 추가될 수 있습니다. |
| `buckets` | map[string]string | 선택 | 구간별 값. 문자열 규칙은 `used`와 같습니다. 현재 쓰이는 키는 `5h`, `7d`, `1m`이며, 프로바이더마다 일부만 나옵니다. |
| `bucket_resets` | map[string]string | 선택 | 구간별 리셋 시각. **형식은 현재 프로바이더마다 다릅니다.** RFC 3339(예: `2026-09-26T08:00:00+09:00`)이거나 문자열로 된 유닉스 초(예: `1790412359`)입니다. 한 형식이라고 가정하지 말고 두 형식을 모두 처리하세요. |
| `reset_credits` | integer | 선택 | Codex나 Claude가 알려준, 만료되지 않은 리셋 크레딧 수. `0`은 보고된 목록에 크레딧이 없다는 뜻이고, 필드가 없으면 개수를 알 수 없다는 뜻입니다. 실시간 값으로 쓰기 전에 `reset_credits_cached_at`을 확인하세요. |
| `reset_credit_target` | string | 선택 | 리셋 확인을 사용량 스냅샷과 연결하는 Codex 인증 지문. 로그인이나 토큰 교체 후 바뀔 수 있으니 영구적인 계정 식별자로 쓰지 마세요. |
| `reset_credit_details` | array | 선택 | Claude OAuth 크레딧 목록. 항목마다 `title`, `count`(남은 크레딧), 선택 필드인 모델·구간 `scope`와 RFC 3339 `expires_at`이 있습니다. Codex의 상세 내용은 `oct usage reset-credit --provider codex[:account] --json`으로 봅니다. |
| `reset_credits_cached_at` | string | 선택 | Claude 리셋 크레딧을 마지막으로 확인한 시각(RFC 3339). 실시간 확인이 아니라 로컬 캐시에서 온 개수일 때만 있습니다. |
| `source_detail` | string | 선택 | 조회에 쓴 인증과 갱신 상태의 진단 정보. 자유 형식이며 값이 고정되어 있지 않습니다. |
| `message` | string | 선택 | 사람이 읽는 진단 메시지 전문. 표 같은 화면에서는 줄여서 보일 수 있지만 JSON에는 전체가 들어갑니다. 고정된 값이 아니므로 파싱은 권장하지 않습니다. |
| `history` | object | 선택 | 로컬 기록으로 계산한 소진 예측: `{"burn_rate_per_hour": 1.8, "eta_at": "2026-11-12T15:04:05Z", "samples": 7, "activity_24h": 12.5}`. 자세한 규칙은 아래에 있습니다. |

`history` 규칙:

- `history`가 있으면 `burn_rate_per_hour`와 `activity_24h`는 항상 있습니다. `eta_at`은 소진 시점을 알 수 없거나 보고된 구간 리셋보다 늦으면 빠집니다.
- 최근 6시간의 로컬 기록이 2개보다 적으면 예측하지 않습니다. 이때 최근 24시간에 활동이 있었으면 `burn_rate_per_hour: 0`, `samples: 0`으로 나오고, 없었으면 `history`가 빠집니다. `--no-trend`로 실행해도 빠집니다.
- 로컬 기록(`~/.oct/state/usage-history.jsonl`)으로만 계산하며 프로바이더 데이터는 쓰지 않습니다.
- `activity_24h`는 주간 구간이 최근 24시간 동안 늘어난 퍼센트포인트이며, 리셋 전후를 합산합니다. 주간 구간은 `7d`, 없으면 가장 많이 쓴 `… 7d` 구간, 그것도 없으면 가장 많이 쓴 이름 있는 구간입니다. 로컬 기록은 줄 수로 제한되므로 24시간보다 짧을 수 있습니다.

선택 필드는 비어 있으면 출력에서 빠집니다(Go `omitempty`). 빈 값으로 들어 있을 것이라고 기대하지 마세요.

## 예시 (일부 생략)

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

## 스트리밍 (`--watch`, 2026-12-17 추가)

`oct usage --json --watch [--interval 60s]`는 프로세스 하나를 계속 실행하면서, 새로고침할 때마다 위와 같은 구조의 JSON을 한 줄로 stdout에 내보냅니다(NDJSON). 첫 스냅샷은 바로 나옵니다. 이후에는 `--interval` 주기마다(0이면 끔), 그리고 stdin에 `refresh` 줄이 들어올 때마다 나옵니다. stdin이 EOF에 이르거나 프로세스가 취소되면 정상 종료합니다. JSON이 아닌 진단 메시지는 stdout이 아니라 stderr로 나갑니다. `--no-alerts`가 없으면 알림은 최대 5분에 한 번 평가합니다.

## 읽는 쪽 권장 사항

- 모르는 필드는 무시하세요. 릴리스 노트 없이 추가될 수 있습니다.
- 없는 선택 필드는 빈 문자열이 아니라 없음으로 처리하세요.
- `used`와 구간 값은 너그러운 십진수 파서로 읽고, `unit`이 같은 값끼리만 비교하세요.
- 리셋까지 남은 시간을 표시할 때는 RFC 3339와 유닉스 초 문자열을 모두 받으세요(위 `bucket_resets` 참고).

## 관련 문서

- [usage.md](../context/usage.md): `oct usage` 명령 참고 문서(플래그, 환경 변수, 테스트용 mock endpoint, 영문)
