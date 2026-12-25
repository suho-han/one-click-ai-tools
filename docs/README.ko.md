<p align="center">
  <img src="https://github.com/suho-han/one-click-ai-tools/raw/main/docs/images/logo.svg" width="96" alt="oct logo">
</p>

<h1 align="center">one-click-ai-tools (oct)</h1>

<p align="center">
  <a href="https://suho-han.github.io/one-click-ai-tools/">웹사이트</a> /
  <a href="https://suho-han.github.io/one-click-ai-tools/download.html">다운로드</a> /
  <a href="https://github.com/suho-han/one-click-ai-tools/releases">릴리스</a>
</p>

<p align="center"><code>brew install suho-han/tap/oct</code></p>

<p align="center">
  <a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square" alt="License: MIT"></a>
</p>

[English](../README.md)

oct는 macOS, Linux, Windows에서 Claude Code, Codex, Copilot 등 AI 코딩 CLI를 한 번에 업데이트하고, 계정별 남은 쿼터를 보여줍니다. 업데이트 예약과 사용량 알림도 지원합니다.

<p align="center">
  <img src="images/menubar-popover.png" alt="oct 메뉴바 팝오버 — 프로바이더별 남은 쿼터" width="440">
  <br><sub>macOS 메뉴바 팝오버 — 프로바이더별 남은 쿼터와 리셋까지 남은 시간 (예시 데이터)</sub>
</p>

## 스크립트로 설치

macOS/Linux — `~/.local/bin/oct`에 설치하고 필요하면 셸 설정에 PATH를 추가합니다:

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

Windows(PowerShell) — 릴리스 zip을 내려받아 검증한 뒤 `%USERPROFILE%\.local\bin`에 `oct.exe`를 설치하고 사용자 PATH에 추가합니다:

```powershell
irm https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.ps1 | iex
```

## 빠른 시작

```bash
oct config                            # 사용할 도구와 계정 선택
oct usage                             # 계정별 사용량 확인
oct agent-update --dry-run --explain  # 업데이트 계획 미리 보기
oct agent-update                      # 업데이트 실행
```

사용량을 계속 보려면 터미널에서 `oct monitor`를 실행하거나 macOS에서 `oct menubar`를 실행하세요.

## 더 알아보기

- [설치 옵션, 지원 도구, 알림과 예약 명령어](guide.md)
- [Codex 계정 추가·재연결, SSH 로그인, API 키 관리](accounts.md)
- [macOS 메뉴바 설정](menubar-settings.ko.md) · [사용량 JSON 형식](usage-json-schema.ko.md)

배포판은 기본적으로 가명 처리된 사용 통계를 수집합니다. `oct config set telemetry-enabled false`로 끌 수 있습니다. [수집 항목과 피드백 보관 기간](privacy.md)

[MIT](../LICENSE) © Suho Han
