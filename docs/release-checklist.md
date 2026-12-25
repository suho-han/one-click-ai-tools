# Release Checklist (GitHub Releases)

## Goal
태그 릴리즈 시 `oct` 바이너리 버전, Git 태그, GitHub Release assets/checksums가 일치하도록 보장합니다.

## Preflight (로컬)
1. 워킹트리 clean 확인
   - `git status --short`
2. 버전 확인
   - `go run main.go --version`
3. 버전 정합성 + 빌드 점검
   - `bash scripts/verify-release-integrity.sh`
4. 테스트
   - `GOTOOLCHAIN=auto go test ./...`
   - `GOTOOLCHAIN=auto go build ./...`

## Release (로컬 자동화)
- GitHub Release
  - `bash scripts/release-package.sh vX.Y.Z`
  - 또는 `bash scripts/release-package.sh auto` — 마지막 릴리스 태그 이후 커밋 메시지(Conventional Commits)로 버전을 자동 계산. 규칙/근거는 AGENTS.md "Automatic version bump" 참고. `bash scripts/next-version.sh` 단독 실행으로 미리보기 가능.
  - 베타: `bash scripts/release-package.sh beta` — 다음 버전의 prerelease 번호를 자동 계산 (`v0.1.13` 다음은 `v0.1.14-beta.1`). 이미 나온 버전에 `-beta.N`을 붙이면 그 버전보다 낮게 정렬되어 아무에게도 제공되지 않으므로 쓰지 않습니다.

동작:
- `cmd/root.go` 버전 갱신
- stable 릴리스면 `CHANGELOG.md`의 `Unreleased` 내용을 해당 버전 섹션으로 이동 (`scripts/cut_changelog.py`, 비어 있으면 중단)
- release commit/tag 생성
- `verify-release-integrity.sh` 실행
- `go test ./...`
- `git push --atomic origin <branch> <tag>` (branch와 tag를 함께 push, 한쪽이 거부되면 둘 다 안 올라감)
- GitHub Actions `goreleaser` workflow 완료 대기
- GitHub Release asset 목록 확인

호환성 wrapper:
- `bash scripts/publish.sh vX.Y.Z` 는 GitHub Release wrapper로 동작합니다.

## CI Release Guard (`.github/workflows/release.yml`)
CI release job는 GitHub Releases를 canonical distribution path로 사용합니다.
트리거:
- `push` on `v*` tags
- `workflow_dispatch` with `release_mode` (`snapshot` / `release`) and `git_ref=vX.Y.Z`

`attest-release-assets` job이 모든 release asset에 Sigstore provenance
attestation을 서명합니다 (`actions/attest-build-provenance` 액션,
`id-token: write` + `attestations: write` 권한 필요. `gh attestation
sign`은 최신 gh CLI에서 제거되어 액션으로 서명합니다). attestation은 "이 artifact가 이
저장소의 GitHub Actions에서 빌드되었다"는 것을 증명하며, checksum이
증명하지 못하는 "릴리스 자체가 변조되지 않았다"를 담당합니다.

`verify-release-assets` job에서 아래 순서로 검증합니다 (attest job
실패 시 verify job은 실행되지 않습니다).
1. `bash scripts/verify-release-integrity.sh` (`RELEASE_TAG=${EFFECTIVE_RELEASE_TAG}`)
2. artifact attestation 검증 (`gh attestation verify`, fail-closed)
3. release asset presence check (`gh release view ... --json assets`)
4. `checksums.txt` 존재 확인

클라이언트 측 검증:
- `oct update`: checksum 검증 후 `gh` CLI가 있으면 attestation 검증
  (best-effort). `gh` 미설정/구버전은 경고 후 진행하고, 검증 실패는
  중단합니다. 강제: `OCT_UPDATE_REQUIRE_ATTESTATION=1`, 비활성:
  `OCT_UPDATE_SKIP_ATTESTATION=1`.
- `scripts/install.sh`: 동일 정책. 강제:
  `OCT_INSTALL_REQUIRE_ATTESTATION=1`, 비활성:
  `OCT_INSTALL_SKIP_ATTESTATION=1`.

수동 재실행 경로:
- GitHub Actions → `goreleaser` → `Run workflow`
- `release_mode=release`
- `git_ref=vX.Y.Z` 지정

정리 원칙:
- package registry publish는 사용하지 않습니다.
- 사용자는 `scripts/install.sh` 또는 `oct update`로 GitHub Release 바이너리를 설치/갱신합니다.

## Manager stability guard
추가 패키지 매니저 지원 또는 manager detection 변경 시 아래를 같이 확인합니다.

### Built-in manager support matrix

| Tool | expected install manager | notes |
| --- | --- | --- |
| Claude Code | `npm` fallback or detected `brew`/`pnpm`/`yarn` | provenance-first detection 우선 |
| Cursor CLI | `cursor-native` (설치됨) 또는 `cursor-agent` (미설치) | 설치돼 있으면 `cursor-agent update`, 없으면 공식 installer |
| OpenCode | `npm` fallback or detected `brew`/`pnpm`/`yarn` | provenance-first detection 우선 |
| OpenAI Codex | `npm` fallback or detected `brew`/`pnpm`/`yarn` | provenance-first detection 우선 |
| Antigravity CLI (`agy`) | `antigravity-installer` | `curl -fsSL https://antigravity.google/cli/install.sh | bash` |
| GitHub Copilot | `npm` fallback | npm local-prefix fallback 포함 |

1. provenance-first detection 회귀 테스트
   - `GOTOOLCHAIN=auto go test ./internal/update -run 'DetectManager|PreferredBinaries|ResolveManagerForInstall|SupportMatrix' -v`
2. 전체 update 패키지 테스트
   - `GOTOOLCHAIN=auto go test ./internal/update -v`
3. binary path correctness 검토
   - 실제 실행 binary path가 manager prefix(`brew --prefix`, `pnpm bin -g`, `npm prefix -g`, `go env GOPATH`, `python3 -m site --user-base`)와 일치하는지 확인
4. dedicated installer 검토
   - Cursor / Antigravity처럼 package-manager가 아닌 공식 installer flow는 `DetectManager()`와 `ResolveManagerForInstall()` 둘 다 전용 manager를 유지해야 함
5. ambiguous fallback 검토
   - `DetectManager()`는 `Unknown`을 반환할 수 있어야 함
   - install/update 경로만 `ResolveManagerForInstall()`로 default manager fallback 허용

## Failure / Rollback Guide
- GitHub Release asset 누락 시
  - `.github/workflows/release.yml`의 `goreleaser`, `darwin-assets`, `verify-release-assets` job 순서 확인
  - `gh release view vX.Y.Z --json assets`로 asset 확인
- 버전 불일치 실패 시
  - `cmd/root.go`의 `Version`과 release tag를 동일하게 수정
  - 재커밋 후 태그 재생성
- checksum 누락 시
  - `darwin-assets` job이 macOS tarball checksum을 `checksums.txt`에 병합했는지 확인
- 잘못된 태그 푸시 시
  - 로컬/원격 태그 삭제 후 올바른 버전으로 재태깅
