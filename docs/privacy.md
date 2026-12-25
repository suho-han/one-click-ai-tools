# 사용 분석과 피드백

[← README](README.ko.md)

끄려면 `oct config set telemetry-enabled false`를 실행하거나 메뉴바 Settings → Automation → General에서 **Share usage analytics**를 끄고 **Save**를 누르세요.

배포판은 기본적으로 사용 분석을 켭니다. 명령 이름, 실행 방식(CLI·메뉴바·비대화형), 버전·OS·기기 제품군, 성공 여부·실행 시간, 명시적으로 선택한 프로바이더와 무작위 설치 ID를 전송합니다. 각 이벤트에는 CPU 아키텍처, 해당 실행의 ID, 스키마 버전과 시각도 들어갑니다. 안내문을 처음 보여 준 실행은 아무것도 전송하지 않습니다. 설치별 재방문도 집계하므로 **완전 익명이 아닌 가명 기반 분석**입니다. 프롬프트, 자격증명, 계정, 명령 인자·옵션 값, 오류 내용, 사용량·비용 및 파일 경로는 전송하지 않습니다. 주기적인 메뉴바 조회와 백그라운드 점검은 제외합니다.

`DO_NOT_TRACK=1`(`0`·`false`·`no`·`off`를 제외한 모든 값) 또는 `OCT_TELEMETRY_ENABLED=false`로 일시적으로 끌 수도 있습니다. 수집 거부는 이미 보관된 기록이나 로컬 설치 ID를 삭제하지 않습니다. ID는 `~/.oct/telemetry/installation-id`에 있으며, 파일을 삭제하면 다음 활성 실행에서 새 ID가 만들어집니다. 분석 기록은 90일간 보관합니다. IP 주소는 분석 기록에 저장하거나 위치 추정에 사용하지 않지만, 네트워크 사업자는 전송 중 발신 IP를 볼 수 있습니다.

## 피드백

`oct feedback`(Windows·macOS·Linux)은 `~/.oct/logs`의 로그(실행 기록 `oct-run.log`, 예약 작업 로그, 메뉴바 로그)에서 최근 부분만 잘라 홈 경로·사용자 이름·이메일·API 키·토큰을 가린 뒤 `~/.oct/feedback/oct-feedback-*.zip`으로 압축합니다. 전송 전에 포함 파일 목록을 보여주고 확인을 받으며(`-y`로 생략), 목적지는 피드백 서버(비공개, `--to server`), GitHub 이슈(**공개**, `--to github`; `gh`에 로그인되어 있으면 이슈를 바로 만들고, 아니면 미리 채운 이슈 페이지를 열어 zip을 끌어다 붙이게 안내), 로컬 저장만(`--to file`) 중에서 고릅니다. 메시지는 인자·`-m`·표준입력으로 넣을 수 있고, `--no-logs`면 메시지만 보냅니다. 서버에 보낸 메시지와 zip은 90일간 보관합니다.

```bash
oct feedback                                         # 메시지 입력 → 목적지 선택 → 확인
oct feedback -m "agent-update가 npm에서 실패" --to server
oct feedback -m "codex 사용량이 0%로 보임" --to github
oct feedback --to file                               # zip만 만들고 전송하지 않음
```

`oct-run.log`는 각 oct 실행의 명령 이름·종료 코드·소요 시간·오류 메시지만 로컬에 기록하며(인자·출력 제외, 최대 약 2MB), 어디에도 자동 전송하지 않습니다. 메뉴바·상태바가 주기적으로 호출하는 성공 실행은 기록하지 않습니다. `OCT_RUN_LOG=0`으로 끌 수 있습니다.

메뉴바 **Settings → About → Project → Feedback**에서 **Send feedback**을 눌렀을 때만 작성한 텍스트와 수신 시각이 전송·저장됩니다. 설치 ID나 계정과 연결하지 않으며, 90일간 보관합니다. 사용 분석 수집 거부와 별개이고 전송 실패 시 자동 재전송하지 않습니다. 비밀번호·API 키·개인정보는 입력하지 마세요.
