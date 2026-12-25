# 계정과 API 키 관리

[← README](README.ko.md)

## 👥 멀티 계정 (codex, kimi, qwen, grok)

계정이 여러 개면 각각의 자격증명 디렉터리를 등록해서 사용량을 함께 볼 수 있습니다.

1. `oct config`에서 **Add codex account…**를 선택하고 로그인합니다. oct가 이메일에서 계정 이름을 자동으로 만듭니다. 이메일을 확인할 수 없으면 이름을 직접 입력합니다.
2. **Manage existing accounts (N)**에서 Enter를 누르고 계정을 선택합니다. **Reconnect**로 다시 로그인하거나 **Disconnect**로 oct 등록만 해제할 수 있습니다. 자격증명 파일은 그대로 남습니다.

### Codex 로그인과 계정별 사용량

codex 계정을 추가할 때 oct는 기본값인 브라우저 로그인(`codex login`)과 기기 코드 로그인(`codex login --device-auth`) 중 하나를 고르게 합니다. 브라우저 콜백이 이 머신에 닿지 않는 SSH/원격 환경에서는 `oct config --device-auth`로 실행하면 선택 프롬프트 없이 `codex login --device-auth`를 쓰고, 다른 기기에서 코드를 입력하면 됩니다. 같은 플래그가 재연결(Reconnect)에도 적용되며, `oct config account add`는 그대로이고 안내 문구가 선택한 방식에 맞는 명령을 알려줍니다.

등록하면 `oct usage` 표에서 해당 프로바이더의 기본 행 대신 `codex:work`, `codex:personal` 같은 계정별 행이 나오고(계정이 하나면 이름은 그대로 `codex`), 컴팩트/스테이터스라인 표기는 `XW`, `KP`처럼 별칭 첫 글자가 붙습니다. 프로바이더를 끄면 계정 행도 사라지며, `oct alert config set-provider-threshold ... --provider codex:work`처럼 알림 대상으로도 쓸 수 있습니다.

### CLI로 계정 관리

```bash
oct config account add codex work                       # CLI: 이름만 쓰면 ~/.codex-work로 자동 파생
oct config account add kimi personal ~/.kimi-code-alt   # 경로를 직접 지정할 수도 있음
oct config account list                                 # 등록 목록 확인
oct config account remove codex work                    # 등록 해제
```

macOS 메뉴바 **Settings → Providers → Accounts**에서도 계정을 추가·수정(이름/홈)·삭제할 수 있습니다. 변경은 **Save changes**로 저장되며, 이미 저장된 계정의 재연결 버튼은 `oct menubar reconnect <provider>:<name>`으로 Terminal 로그인을 엽니다(`key`/`env` 자격증명 항목은 Settings에 노출되지 않고 보존됩니다).

## 🔑 대화형 API 키 관리 — `oct config`

API 키 등록은 `commandcode`, `kimi`, `zai`, `deepseek`, `openrouter`, `minimax`, `grok`, `copilot`을 지원합니다. 키는 `~/.oct/config.yaml`의 `provider_api_keys.<provider>`에 저장되고(Copilot은 `github_api_token`), 우선순위는 **oct config → 환경 변수 → 프로바이더 파일/CLI**입니다.

```bash
oct config credential list [--json]              # 키 상태·소스 확인 (마스킹, credentials 별칭)
oct config credential set <provider> [--stdin]   # 키 등록·교체 (TTY에서는 숨김 입력)
oct config credential remove <provider>          # oct에 저장한 키만 삭제
oct config credential test <provider> [--json]   # usage API로 연결 테스트 (15초 제한)
```

`oct config` 화면에서 Command Code·Copilot·Kimi·MiniMax는 도구 행 아래 **🔑 API key** 행으로, 도구 행이 없는 deepseek·grok·openrouter·zai는 **API keys (N registered)…** 그룹으로 표시됩니다. 키 행에서 Enter를 누르면 키 등록·교체, 연결 테스트, 삭제를 할 수 있습니다.

<details>
<summary><b>🖥️ 화면 예시와 동작 상세</b></summary>

🔑 API key 행은 해당 도구가 체크되어 활성화된 경우에만 표시됩니다. **API keys (N registered)…** 그룹은 ABC순이며, 등록 개수는 이 그룹에 속한 키만 셉니다. 도구 순서는 유지됩니다.

```text
  [x] Command Code
    ▸ 🔑 ✓ API key ****dCGY source=config:commandcode · test ok 120ms
  …
  [x] MiniMax
    ▸ 🔑 — API key not registered
  ▾ API keys (1 registered)…
    ▾ 🔑 ✓ deepseek API key ****1234 source=config:deepseek
        Set / replace key…
        Test connection
        Remove key
    ▸ 🔑 — grok API key not registered
    ▸ 🔑 — openrouter API key not registered
    ▸ 🔑 — zai API key not registered
  [ ] Choose all
  [ ] Confirm
Last test — commandcode: ok 120ms

[Use ↑/↓ to move]
```

**Set / replace key…**는 화면 밖에서 키를 숨김 입력받습니다. **Test connection** 결과는 프로바이더 행의 `✓ · test ok 134ms` 또는 `✗ · test failed: 메시지`와 도움말 위 **Last test — …** 한 줄에 표시됩니다. 화면 밖에는 테스트 결과를 출력하지 않습니다. 실패 메시지는 비밀 값을 제거하며, 행 메시지는 최대 40자, Last test는 터미널 너비에 맞춰 줄임 처리합니다. Last test는 현재 세션에서 다음 테스트가 대체할 때까지 유지됩니다. 키 등록·교체·삭제는 해당 행의 테스트 표시만 초기화합니다. **Remove key**는 oct 설정에 저장된 키가 있을 때만 표시됩니다. 각 작업은 결과 화면을 표시하고 Enter를 누르면 설정으로 돌아옵니다. 작업 후 같은 프로바이더 행으로 돌아오며 도구 선택과 펼친 상태를 유지합니다. 키 관리 행은 도구 선택·전체 선택·정렬·`enabled_tools` 저장에 포함되지 않습니다. **Confirm**으로 도구 선택을 저장하고, 취소하면 선택은 저장하지 않습니다(이미 완료한 키 변경은 유지).

표시되는 키는 마스킹되며 그룹 등록 개수는 config·환경 변수·파일을 빠르게 조회한 결과입니다. Copilot의 `gh auth token` 인증은 연결 테스트나 `credential list`에서 확인합니다. stdin이 터미널이 아니면 기존 순차 키 입력·테스트 프롬프트를 사용합니다.

</details>

<details>
<summary><b>🔒 키 저장·마스킹 규칙</b></summary>

파일·임시 파일은 0600, 디렉터리는 0700으로 저장합니다. 별도 계정 home은 해당 계정의 자격증명만 사용합니다. 목록은 긴 키의 마지막 4자만 표시하고 8자 이하는 `****`로 표시합니다. 키를 삭제하면 환경 변수·프로바이더 파일의 값이 다시 사용될 수 있습니다. 일반 `config list --json`/`config update --payload`에는 secret 필드를 추가하지 않습니다.

</details>
