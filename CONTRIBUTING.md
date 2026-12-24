# Contributing to one-click-ai-tools (oct)

Start with the [English README](README.md) or [Korean README](docs/README.ko.md).
The [Code of Conduct](CODE_OF_CONDUCT.md) applies to all project spaces.

## Set up locally

Create a topic branch from the latest `dev` and target `dev` in your pull request.
Use Go 1.26.0 or newer as specified in [go.mod](go.mod). Run these commands
from the repository root.

```bash
go run main.go help
go build -o oct main.go
./oct agent-update --dry-run --explain
```

Keep `--dry-run` when inspecting update plans. Without it, `agent-update` can
install or update tools on your machine. For usage tests, follow the
[local test guide](context/local_test.md) to use mock endpoints and test
credentials. A regular `oct usage` can contact providers using your saved login.

## What to change and test

- **CLI** — Cobra commands live in `cmd/` and core logic in `internal/`. Add
  tests alongside the code and cover changes to CLI behavior in `cmd/*_test.go`.
  Run `gofmt` on changed Go files and `GOTOOLCHAIN=auto go test ./...` before
  committing code changes.
- **macOS menu bar** — [OctMenubar](macos/OctMenubar/Package.swift) targets
  macOS 14+ and Swift tools 6.0. Use full Xcode to run
  `swift test --package-path macos/OctMenubar` and build the helper with
  `./oct menubar build-helper`. Check the affected screens on macOS.
- **Documentation** — Keep both READMEs short. Put detailed instructions in
  the [English](docs/guide.en.md) and [Korean](docs/guide.md) guides or the
  corresponding account and privacy pages. For docs-only changes, check the
  diff, links, image paths, and command descriptions. No build is needed.

The [smoke workflow](.github/workflows/smoke-matrix.yml) checks pull requests
and pushes to `main` on Linux, macOS, and Windows. To reproduce its Go checks
locally on your platform, run the following.

```bash
go test ./cmd -run TestRootVersionIsSemver -v
go test -shuffle=on ./...
go build ./...
```

## Submit a pull request

- Keep each commit focused. Use Conventional Commits, for example
  `fix(usage): handle expired sessions` or `docs: clarify account setup`.
  The optional [commit-msg hook](.githooks/commit-msg) warns about formatting.
  Enable it with `git config core.hooksPath .githooks`.
- Explain the problem, the change, and how you verified it. Link related
  issues and flag anything that can install packages or schedule background work.
- For UI changes, include a screenshot or short terminal transcript. Redact
  account names, credentials, and local paths before sharing.

## Releases for maintainers

`main` is the release branch. When enabled, the [auto-release workflow](.github/workflows/auto-release.yml)
checks pushes to `main` for release-worthy commits since the last release tag.
The publish job uses the `release` environment and its configured approval rules.

Preview the next version with `bash scripts/next-version.sh`. Follow the
[release checklist](docs/release-checklist.md) for an authorized manual release.
`scripts/release-package.sh` can commit, tag, push, and publish a release.
