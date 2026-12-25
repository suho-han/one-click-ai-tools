# 설치와 명령어 가이드

[← README](README.ko.md)

### 🌐 설치 (GitHub Releases)

macOS/Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

OS/CPU에 맞는 바이너리를 checksum 검증 후 `~/.local/bin/oct`에 설치합니다. 터미널에서 실행하면 `oct config` → 메뉴바 헬퍼(macOS) → `oct -h` 순으로 이어지고, PATH에 `~/.local/bin`이 없으면 셸 설정 파일에 한 번만 추가합니다. 설치가 끝나면 저장소에 star를 남길지 묻습니다(기본 N). `gh`가 로그인되어 있으면 API로 바로 star 처리하고, 아니면 저장소 페이지를 엽니다. `OCT_INSTALL_ASK_STAR=0`으로 건너뛸 수 있습니다.

Windows(PowerShell):

```powershell
irm https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.ps1 | iex
```

OS/CPU에 맞는 릴리스 zip을 받아 SHA256 checksum과(`gh`가 있으면) attestation을 검증한 뒤 `%USERPROFILE%\.local\bin`에 `oct.exe`를 설치하고 사용자 PATH에 추가하며, 대화형 터미널이면 `oct config`를 실행합니다. `OCT_VERSION`, `OCT_INSTALL_DIR`, `OCT_INSTALL_SKIP_PATH=1`, `OCT_INSTALL_RUN_CONFIG=0`, `OCT_INSTALL_DRY_RUN=1`로 동작을 바꿀 수 있습니다.

<details>
<summary><b>🔧 설치 옵션 — 특정 버전 · 경로 변경 · 재설치</b></summary>

```bash
# 특정 버전 설치
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6 sh

# 베타/prerelease 설치 — 안정판 oct를 덮지 않고 oct-beta 명령으로 함께 설치되며,
# 메뉴바 헬퍼도 별도 이름(OctMenubarApp-beta)으로 분리 실행됩니다
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6-beta.1 sh

# 설치 경로 변경
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_INSTALL_DIR=/usr/local/bin sh

# 이미 설치된 바이너리 제거 (재설치 전)
rm -f ~/.local/bin/oct ~/.local/bin/OctMenubarApp
rm -rf ~/.local/bin/OctMenubarApp.app
```

</details>

### 🍺 설치 (Homebrew)

```bash
brew install suho-han/tap/oct
```

Formula는 최신 stable GitHub Release를 추적합니다. prerelease는 install.sh 채널을 이용하세요.

[계정과 API 키](accounts.md) · [사용 분석과 피드백](privacy.md)

## 🗺️ 명령어 지도

| 단계 | 명령어 | 하는 일 |
| --- | --- | --- |
| ⚙️&nbsp;설&#8288;정 | `oct config` | 도구·프로바이더 선택, API 키 관리 (인터랙티브) |
| 🔑&nbsp;자&#8288;격&#8288;증&#8288;명 | `oct config credential list\|set\|remove\|test` | API 키 상태 확인·등록·삭제·연결 테스트 (마스킹, 숨김 입력) |
| 🔄&nbsp;업&#8288;데&#8288;이&#8288;트 | `oct agent-update` | 설치된 AI CLI 전부 업데이트 (`--dry-run --explain` 사전 점검) |
| 📊&nbsp;감&#8288;시 | `oct usage` | 전 프로바이더 쿼터 1회 조회 (`--json`, `--compact`, `--notify`) |
| 📊&nbsp;감&#8288;시 | `oct statusline` | 상태바(waybar/polybar/SwiftBar/xbar/zsh) 스니펫·플러그인 |
| 📊&nbsp;감&#8288;시 | `oct monitor` | 상시 갱신 화면 (`--interval`, `--once`) |
| 📊&nbsp;감&#8288;시 | `oct menubar` | macOS 메뉴바에 상시 표시 |
| 🔔&nbsp;알&#8288;림 | `oct alert` | 인터랙티브 알림 설정 (`config`·`test`·`snooze`) |
| ⏰&nbsp;예&#8288;약 | `oct schedule` | agent-update / session-refresh를 OS 스케줄러에 등록 |
| ⏰&nbsp;예&#8288;약 | `oct session-refresh` | 프롬프트 없이 세션·인증 상태만 점검 (`--dry-run`) |
| 🩺&nbsp;진&#8288;단 | `oct doctor` | PATH·bootstrap·자격증명 소스 진단 |
| 🩺&nbsp;진&#8288;단 | `oct update` | oct 자체 업데이트 |
| 🧪&nbsp;개&#8288;발 | `oct release-doctor` | 릴리스 전 점검 한 번에 보기 |
| 💬&nbsp;피&#8288;드&#8288;백 | `oct feedback` | 메시지와 함께 실행 로그(마스킹·압축)를 피드백 서버 또는 GitHub 이슈로 전송 |

`oct --help`는 사용 빈도 기준으로 그룹핑해 보여줍니다 (Core / Configuration & Scheduling / Update & Maintenance).

## 🔄 전부 업데이트 — `oct agent-update`

```bash
oct agent-update                      # 전체 업데이트 실행
oct agent-update --dry-run --explain  # 실행 없이 도구별 감지 매니저와 계획만 출력
```

도구마다 설치 경로와 매니저를 감지합니다. 지원 매니저: `brew`, `npm`, `pnpm`, `yarn`, `cargo`, `go-install`, `pip`, Cursor/Antigravity 공식 인스톨러 — 상세 매트릭스는 아래 [Manager Support Matrix](#-manager-support-matrix).

## 📊 전부 쿼터 감시 — `oct usage` / `oct monitor` / `oct menubar` / `oct alert`

```bash
oct usage                        # 1회 조회
oct usage --compact              # C-45% X-25% 형태 요약
oct usage --json                 # JSON 출력
oct usage --notify               # 임계값 규칙에 따라 알림 발송
oct usage --no-trend             # 소진 예측(ETA) 없이 출력
```

`oct usage`는 최근 6시간 기록으로 소진 속도와 `ETA`를 계산합니다. `--json` 출력 구조는 [docs/usage-json-schema.ko.md](usage-json-schema.ko.md)에 정리돼 있습니다.

<details>
<summary><b>🗂️ 사용 기록 보존과 페치 타임아웃</b></summary>

라이브 조회 결과는 `~/.oct/state/usage-history.jsonl`에 쌓이며 30일/2만 줄까지 보존합니다. `--no-history` 또는 `OCT_USAGE_HISTORY=0`으로 기록을 끌 수 있습니다.

`oct usage --json`의 전체 페치 deadline(기본 15초)은 `OCT_USAGE_FETCH_TIMEOUT` 환경변수로 조정할 수 있습니다 (예: `OCT_USAGE_FETCH_TIMEOUT=8s oct usage`). 5~18초 범위로 클램프되어 menubar helper의 20초 프로세스 타임아웃 안에 항상 부분 결과가 도착합니다.

</details>

<details>
<summary><b>🖥️ 상태바 연동 — waybar / polybar / swiftbar (스크립트 작성자용)</b></summary>

리눅스/macOS 상태바 연동용 `--format` 모드 (심각도에 따라 warn 85% / crit 95% 색상):

```bash
oct usage --format waybar        # waybar custom/script 모듈용 JSON (text/tooltip/class)
oct usage --format polybar       # polybar custom script용 한 줄 (%{F#...} 색상, % 이스케이프)
oct usage --format swiftbar      # SwiftBar 플러그인 프로토콜 (타이틀 + 드롭다운 메뉴)
oct usage --format waybar --from-snapshot   # 라이브 fetch 대신 마지막 oct monitor 스냅샷 사용
```

`--from-snapshot`은 `~/.oct/state/usage-latest.json`(`oct monitor`가 매 사이클
기록)을 읽으므로, 상태바가 짧은 폴링 간격으로 재실행해도 프로바이더 전체
fan-out이 발생하지 않습니다. 한 시간이 넘은 스냅샷은 거부하며
`--snapshot-max-age`로 바꿀 수 있습니다(`0`은 제한 없음). waybar/polybar/swiftbar와 `--compact`는 모두
remaining 기준으로 표시합니다.

설정 파일을 직접 쓰지 않고 스니펫/플러그인을 생성할 수도 있습니다:

```bash
oct statusline config            # 인자 없이 실행하면 대상 선택 피커 (install도 동일)
oct statusline config waybar     # custom/oct 모듈 JSON 스니펫 (stdout만 출력)
oct statusline config polybar    # [module/oct] INI 스니펫
oct statusline config xbar       # xbar/SwiftBar 플러그인 스크립트
oct statusline config zsh        # zsh 통합 스니펫 (완성 캐시 + 선택적 프롬프트 세그먼트)
oct statusline install xbar      # 플러그인 파일 설치 (0755, --dir/--force)
oct completion <bash|zsh|fish>   # 셸 완성 스크립트 출력
```

Oh My Zsh 설치:

```bash
oct statusline install zsh      # $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh 에 설치
# ~/.zshrc: plugins+=(oct)
# ~/.zshrc (oh-my-zsh 로드 전): export OCT_PROMPT=1   # 프롬프트 세그먼트 활성화 (선택)
# 수동 설치(fallback): oct statusline config zsh > $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
```

statusline 포맷은 값 없는 프로바이더(미구성·데이터 없음 — `?` 토큰)는 숨기고
실패(401 등)는 유지합니다. 숨겨진 개수는 툴팁 마지막 줄에 표시됩니다.

</details>

```bash
oct monitor --interval 10s       # 10초 갱신 상시 화면
oct monitor --once --sort-by used --desc --top 5 --compact
```

<details>
<summary><b>🔔 고급 알림 설정 — oct alert config / snooze</b></summary>

서브커맨드 없이 `oct alert`를 실행하면 방향키/키 입력 기반 인터랙티브 알림 설정이 열립니다.

```bash
oct alert

# CLI로 세부 조정
oct alert config show            # 스크립트용은 --json
oct alert config set enabled true
oct alert config set threshold_percent 85
oct alert config set quiet 2h
oct alert config set-provider-threshold 5h 90 --provider codex
oct alert test --provider codex --window 5h --value 91
oct alert snooze set --duration 2h
```

</details>

## ⏰ 유지보수 예약 — `oct schedule` / `oct session-refresh`

```bash
oct schedule enable --task agent-update --interval daily --hour 9   # 매일 9시 전체 업데이트
oct schedule enable --task session-refresh --interval 6h            # 6시간마다 세션 점검
oct schedule --task agent-update                                    # 등록 상태 확인
oct session-refresh --dry-run                                       # 토큰 소모 없이 수동 점검
```

## 🤖 지원 AI 에이전트 (업데이트 대상)

- <img src="images/logos/claude-code.svg" width="18" height="18" alt=""> **Claude Code** (`@anthropic-ai/claude-code`)
- <img src="images/logos/commandcode.svg" width="18" height="18" alt=""> **Command Code** (`command-code`, binary: `commandcode` / `cmd`)
- <img src="images/logos/codex.svg" width="18" height="18" alt=""> **OpenAI Codex** (`@openai/codex`)
- <img src="images/logos/antigravity.svg" width="18" height="18" alt=""> **Antigravity CLI** (공식 인스톨러, binary: `agy`)
- <img src="images/logos/copilot.svg" width="18" height="18" alt=""> **GitHub Copilot** (`@github/copilot`)
- <img src="images/logos/cursor.svg" width="18" height="18" alt=""> **Cursor CLI** (설치돼 있으면 `cursor-agent update`, 없으면 공식 설치 스크립트 `cursor.com/install`)
- <img src="images/logos/opencode.svg" width="18" height="18" alt=""> **OpenCode** (`opencode-ai`)
- <img src="images/logos/kimi.svg" width="18" height="18" alt=""> **Kimi Code** (`@moonshot-ai/kimi-code`, binary: `kimi`) — (experimental)
- <img src="images/logos/qwen.svg" width="18" height="18" alt=""> **Qwen Code** (`@qwen-code/qwen-code`, binary: `qwen`) — (experimental)
- <img src="images/logos/minimax.svg" width="18" height="18" alt=""> **MiniMax** (`mmx-cli`, binary: `mmx`) — (experimental)

### 👀 사용량 전용 프로바이더 (설치 대상 아님, opt-in)

설치/업데이트 대상 CLI는 아니지만 사용량 조회만 지원합니다. `agent_order` 또는 `enabled_tools`에 이름을 넣으면 표에 나타납니다 (예: `oct config set tools zai`). `oct config set tools none`은 모두 끄고 `all`은 모두 켭니다.

- <img src="images/logos/zai.svg" width="18" height="18" alt=""> **Z.ai (GLM Coding Plan)** — `ZAI_API_KEY` / `ZHIPU_API_KEY`, 또는 opencode `zai-coding-plan` 로그인 — (experimental)
- <img src="images/logos/deepseek.svg" width="18" height="18" alt=""> **DeepSeek** — `DEEPSEEK_API_KEY` — (experimental)
- <img src="images/logos/openrouter.svg" width="18" height="18" alt=""> **OpenRouter** — `OPENROUTER_API_KEY`
- <img src="images/logos/grok.svg" width="18" height="18" alt=""> **Grok (xAI SuperGrok)** — `grok login` 자격증명 또는 `GROK_OAUTH_TOKEN` — (experimental)

`(experimental)`는 실구독 API 응답에 대한 라이브 검증이 아직 안 된 통합이라는 뜻입니다 (라이브 검증 완료: Codex, Claude, Command Code, OpenCode, Antigravity, OpenRouter).

## 🍎 메뉴바 헬퍼 (macOS)

macOS 릴리즈 tarball(`oct` 설치 스크립트, `oct update`)에는 Swift menubar helper가 함께 들어 있어 `oct`와 같은 디렉터리(기본 `~/.local/bin`)에 자동 설치됩니다. 소스에서 직접 빌드할 수도 있습니다.

```bash
oct menubar                # 메뉴바 앱 실행
oct menubar doctor         # helper 탐색/launch 상태 점검
oct menubar build-helper   # Swift helper build
oct menubar install-helper # ~/.local/bin/OctMenubarApp.app 로 설치
```

<table>
  <tr>
    <td><img src="images/settings-providers.png" alt="Settings — Providers" width="400"></td>
    <td><img src="images/settings-display.png" alt="Settings — Display" width="400"></td>
  </tr>
  <tr>
    <td><img src="images/settings-alerts.png" alt="Settings — Alerts" width="400"></td>
    <td><img src="images/settings-automation.png" alt="Settings — Automation" width="400"></td>
  </tr>
</table>
<p align="center"><sub>메뉴바 Settings — Providers · Display · Alerts · Automation 탭 (예시 데이터)</sub></p>

<details>
<summary><b>⚙️ Settings 화면 구성</b></summary>

Settings는 Providers(도구 선택·업데이트), Display(외형·사용량 표시), Alerts(전역 알림), Automation(세션 갱신·로그인 시 실행·사용 분석), About(버전·업데이트 확인·프로젝트 링크) 탭으로 나뉘며, 변경한 설정은 창 하단의 **Save changes**로 저장합니다. Alerts 탭은 전역 설정만 다루므로 프로바이더별 임계값과 snooze는 `oct alert config ...` / `oct alert snooze ...`를 사용하세요. 탭별 세부 동작은 [docs/menubar-settings.ko.md](menubar-settings.ko.md)를 참고하세요.

</details>

## 🧰 Manager Support Matrix

<details>
<summary><b>펼쳐서 보기 — 감지 기준 · 설치 명령 · built-in 사용처</b></summary>

| Manager | 감지 기준 | 설치 경로 | built-in 사용처 |
| --- | --- | --- | --- |
| `brew` | `brew --prefix` 하위 binary 또는 `brew list` | `brew upgrade <formula>` | Homebrew로 설치된 Claude/Cursor/OpenCode/Codex |
| `npm` | `npm prefix -g` 또는 `npm list -g` | `npm install -g <package>` | Claude/Command Code/OpenCode/Codex/Copilot 기본 fallback |
| `pnpm` | `pnpm bin -g` 또는 `pnpm list -g` | `pnpm add -g <package>` | provenance 기반 감지만 지원 |
| `yarn` | `yarn global bin` 또는 `yarn global list` | `yarn global add <package>` | provenance 기반 감지만 지원 |
| `cargo` | `cargo:` package prefix 또는 cargo bin path | `cargo install <crate> --locked` | explicit package override |
| `go-install` | `go:` package prefix 또는 `go env GOPATH` bin path | `go install <package>@latest` | explicit package override |
| `pip` | `pip:` package prefix 또는 `python3 -m site --user-base` bin path | `python3 -m pip install --upgrade <package>` | explicit package override |
| `cursor-native` | `PATH`의 `cursor-agent`에 `update` subcommand가 있을 때 | `cursor-agent update` | 설치된 Cursor CLI |
| `cursor-agent` | tool identity (`cursor-agent` / `cursor` / `agent`) | `curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsS https://cursor.com/install \| bash` | 설치되지 않은 Cursor CLI |
| `antigravity-installer` | tool identity (`agy` / `antigravity`, legacy `gemini*`) | `curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL https://antigravity.google/cli/install.sh \| bash` | Antigravity CLI |

이 built-in support matrix는 `internal/update/manager_test.go`에서 회귀 테스트로 고정합니다.

</details>

## ✅ Requirements

- **사용자**: macOS agent-update 지원에는 Homebrew (Linux/Windows는 CLI 기능만)
- **개발자 (소스 빌드/테스트)**: **Go >= 1.25**

## 🚢 Release

- 기본 배포 채널: GitHub Releases + `scripts/install.sh`
- 로컬 릴리스 래퍼: `bash scripts/release-package.sh vX.Y.Z`
