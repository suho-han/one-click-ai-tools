# Installation and command guide

[← README](../README.md)

### 🌐 Installation (GitHub Releases)

macOS/Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

Installs the matching release binary to `~/.local/bin/oct` after checksum verification. From a terminal it then runs `oct config` → the menubar helper (macOS) → `oct -h`, and adds `~/.local/bin` to your shell rc file once if it is not on PATH. At the end it asks whether to star the repository (default N): with an authenticated `gh` CLI it stars via the GitHub API, otherwise it opens the repository page. Set `OCT_INSTALL_ASK_STAR=0` to skip the prompt.

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.ps1 | iex
```

Downloads the matching release zip, verifies its SHA256 checksum (and `gh` attestation when available), installs `oct.exe` to `%USERPROFILE%\.local\bin`, adds that directory to your user PATH, and runs `oct config` in an interactive terminal. Override with `OCT_VERSION`, `OCT_INSTALL_DIR`, `OCT_INSTALL_SKIP_PATH=1`, `OCT_INSTALL_RUN_CONFIG=0`, or `OCT_INSTALL_DRY_RUN=1`.

<details>
<summary><b>🔧 Install options — pinned version · custom path · reinstall</b></summary>

```bash
# Install a specific version
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6 sh

# Install a beta/prerelease: it installs beside stable oct as oct-beta, and its
# menubar helper (OctMenubarApp-beta) runs separately too
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_VERSION=v0.1.6-beta.1 sh

# Install somewhere else
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | OCT_INSTALL_DIR=/usr/local/bin sh

# Remove an existing install (before reinstalling)
rm -f ~/.local/bin/oct ~/.local/bin/OctMenubarApp
rm -rf ~/.local/bin/OctMenubarApp.app
```

</details>

### 🍺 Installation (Homebrew)

```bash
brew install suho-han/tap/oct
```

The formula tracks the latest stable GitHub Release; prereleases stay on the install.sh channel.

[Accounts](accounts.en.md) · [Analytics and feedback](privacy.en.md)

## 🗺️ Command map

| Step | Command | What it does |
| --- | --- | --- |
| ⚙️&nbsp;Setup | `oct config` | pick tools/providers and usage display settings (interactive; notifications are separate) |
| 🔄&nbsp;Update | `oct agent-update` | update every installed AI CLI (`--dry-run --explain` to preview) |
| 📊&nbsp;Watch | `oct usage` | one-shot quota snapshot (`--json`, `--compact`, `--format waybar/polybar/swiftbar`, `--notify`) |
| 📊&nbsp;Watch | `oct statusline` | paste-ready snippets for waybar/polybar/SwiftBar/xbar/zsh (`config`) and plugin install (`install`) |
| 📊&nbsp;Watch | `oct monitor` | always-on refreshing screen (`--interval`, `--once`, sort/filter) |
| 📊&nbsp;Watch | `oct menubar` | persistent macOS menu bar display |
| 🔔&nbsp;Alert | `oct alert` | bare command opens arrow/key-based interactive alert setup; supports `config`, provider thresholds, `test`, and `snooze` |
| ⏰&nbsp;Schedule | `oct schedule` | register agent-update / session-refresh with the OS scheduler |
| ⏰&nbsp;Schedule | `oct session-refresh` | probe session/auth state without sending prompts (`--dry-run`) |
| 🩺&nbsp;Diagnostics | `oct doctor` | shell PATH / bootstrap diagnostics; `credentials` reports each provider's credential source |
| 🩺&nbsp;Diagnostics | `oct update` | update oct itself |
| 🧪&nbsp;Development | `oct release-doctor` | one compact release preflight report |

`oct --help` groups commands by frequency of use (Core / Configuration & Scheduling / Update & Maintenance).

## 🔄 Update them all — `oct agent-update`

```bash
oct agent-update                      # update everything
oct agent-update --dry-run --explain  # print each tool's detected manager and plan, execute nothing
```

oct detects the install manager per tool. Supported: `brew`, `npm`, `pnpm`, `yarn`, `cargo`, `go-install`, `pip`, plus the Cursor/Antigravity official installers — see the [Manager Support Matrix](#-manager-support-matrix) below.

## 📊 Watch every quota plan — `oct usage` / `oct monitor` / `oct menubar` / `oct alert`

```bash
oct usage                        # one-shot snapshot
oct usage --compact              # compact summary (C-45% X-25%)
oct usage --json                 # JSON output
oct usage --notify               # send alerts per threshold/cooldown rules
```

`oct usage` computes burn rate and `ETA` from the last six hours of samples. The `--json` output shape is a documented stable contract: see [docs/usage-json-schema.md](usage-json-schema.md).

<details>
<summary><b>🗂️ Usage history and fetch timeout</b></summary>

Live results are appended to `~/.oct/state/usage-history.jsonl` and kept for 30 days / 20,000 lines. Disable recording with `--no-history` or `OCT_USAGE_HISTORY=0`.

The overall fetch deadline of `oct usage --json` (15s by default) is tunable via the `OCT_USAGE_FETCH_TIMEOUT` environment variable (e.g. `OCT_USAGE_FETCH_TIMEOUT=8s oct usage`). It is clamped to the 5–18s range, so a partial result always arrives within the menubar helper's 20s process timeout.

</details>

<details>
<summary><b>🖥️ Statusbar integration — waybar / polybar / swiftbar (for script authors)</b></summary>

Statusbar integration via `--format` (colors escalate at warn 85% / crit 95%):

```bash
oct usage --format waybar        # JSON for a waybar custom/script module (text/tooltip/class)
oct usage --format polybar       # one line for a polybar custom script (%{F#...} colors, escaped %)
oct usage --format swiftbar      # SwiftBar plugin protocol (title + dropdown menu)
oct usage --format waybar --from-snapshot   # render the last oct monitor snapshot instead of fetching live
oct statusline config            # no argument: opens a target picker (same for `install`)
oct statusline config zsh        # zsh integration (cached completion + optional prompt segment)
oct statusline install zsh       # install oct.plugin.zsh for Oh My Zsh (0644, --dir/--force)
oct completion <bash|zsh|fish>   # print a shell completion script
```

Oh My Zsh setup:

```bash
oct statusline install zsh                        # writes $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
# ~/.zshrc: plugins+=(oct)
# ~/.zshrc before oh-my-zsh loads: export OCT_PROMPT=1   # optional prompt segment
# manual fallback: oct statusline config zsh > $ZSH_CUSTOM/plugins/oct/oct.plugin.zsh
```

When Oh My Zsh is not detected, `install zsh` refuses and asks for `--dir`
(e.g. `--dir ~/.config/oct/zsh`); `oct statusline config zsh` always prints the
snippet for manual installs.

`--from-snapshot` reads `~/.oct/state/usage-latest.json` (written every
`oct monitor` cycle), so a statusbar can re-run oct on a short poll interval
without triggering a full provider fan-out. It refuses a snapshot older than one
hour; change that with `--snapshot-max-age` (`0` accepts any). waybar/polybar/swiftbar and
`--compact` all show remaining quota.

Statusline formats hide providers with no usable value (unconfigured, no data
— the "?" tokens) while keeping real failures (401s) visible; the tooltip's
last line counts what was hidden.

</details>

```bash
oct monitor --interval 10s       # always-on view, 10s refresh
oct monitor --once --sort-by used --desc --top 5 --compact
```

<details>
<summary><b>🔔 Advanced alert settings — oct alert config / snooze</b></summary>

Running `oct alert` with no subcommand opens the arrow/key-based interactive alert setup.

```bash
oct alert

# fine-tune from the CLI
oct alert config show            # --json for scripts
oct alert config set enabled true
oct alert config set threshold_percent 85
oct alert config set quiet 2h
oct alert config set-provider-threshold 5h 90 --provider codex
oct alert test --provider codex --window 5h --value 91
oct alert snooze set --duration 2h
```

</details>

## ⏰ Schedule the maintenance — `oct schedule` / `oct session-refresh`

```bash
oct schedule enable --task agent-update --interval daily --hour 9   # daily 9am full update
oct schedule enable --task session-refresh --interval 6h            # session probe every 6h
oct schedule --task agent-update                                    # show registration status
oct session-refresh --dry-run                                       # manual probe, zero tokens
```

## 🤖 Supported AI Agents (update targets)

- <img src="images/logos/claude-code.svg" width="18" height="18" alt=""> **Claude Code** (`@anthropic-ai/claude-code`)
- <img src="images/logos/commandcode.svg" width="18" height="18" alt=""> **Command Code** (`command-code`, binary: `commandcode` / `cmd`)
- <img src="images/logos/codex.svg" width="18" height="18" alt=""> **OpenAI Codex** (`@openai/codex`)
- <img src="images/logos/antigravity.svg" width="18" height="18" alt=""> **Antigravity CLI** (official installer, binary: `agy`)
- <img src="images/logos/copilot.svg" width="18" height="18" alt=""> **GitHub Copilot** (`@github/copilot`)
- <img src="images/logos/cursor.svg" width="18" height="18" alt=""> **Cursor CLI** (`cursor-agent update` when installed; otherwise the official install script from `cursor.com/install`)
- <img src="images/logos/opencode.svg" width="18" height="18" alt=""> **OpenCode** (`opencode-ai`)
- <img src="images/logos/kimi.svg" width="18" height="18" alt=""> **Kimi Code** (`@moonshot-ai/kimi-code`, binary: `kimi`) — (experimental)
- <img src="images/logos/qwen.svg" width="18" height="18" alt=""> **Qwen Code** (`@qwen-code/qwen-code`, binary: `qwen`) — (experimental)
- <img src="images/logos/minimax.svg" width="18" height="18" alt=""> **MiniMax** (`mmx-cli`, binary: `mmx`) — (experimental)

### 👀 Standalone usage providers (usage-only, no CLI managed)

These are plan/account services with no installable CLI; `oct usage` reports them only when listed in `agent_order` or `enabled_tools` (e.g. `oct config set tools zai`). `oct config set tools none` turns every tool off and `all` turns every tool on.

- <img src="images/logos/zai.svg" width="18" height="18" alt=""> **Z.ai (GLM Coding Plan)** — `ZAI_API_KEY` / `ZHIPU_API_KEY`, or an OpenCode `zai-coding-plan` login — (experimental)
- <img src="images/logos/deepseek.svg" width="18" height="18" alt=""> **DeepSeek** — `DEEPSEEK_API_KEY` — (experimental)
- <img src="images/logos/openrouter.svg" width="18" height="18" alt=""> **OpenRouter** — `OPENROUTER_API_KEY`
- <img src="images/logos/grok.svg" width="18" height="18" alt=""> **Grok (xAI SuperGrok)** — `grok login` credential or `GROK_OAUTH_TOKEN` — (experimental)

`(experimental)` marks usage integrations whose live API responses have not been verified against a real subscription yet (verified live: Codex, Claude, Command Code, OpenCode, Antigravity, OpenRouter).

## 🍎 Menubar helper (macOS)

macOS release tarballs bundle the Swift menubar helper: the install script and `oct update` install it next to `oct` (default `~/.local/bin`). You can still build it from source yourself.

```bash
oct menubar                # run the menu bar app
oct menubar doctor         # inspect helper resolution / launch mode
oct menubar build-helper   # build the Swift helper
oct menubar install-helper # install to ~/.local/bin/OctMenubarApp.app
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
<p align="center"><sub>Menubar Settings — Providers · Display · Alerts · Automation tabs (sample data)</sub></p>

<details>
<summary><b>⚙️ Settings window overview</b></summary>

Settings has Providers (selection and updates), Display (appearance and usage), Alerts (global rules), Automation (session refresh, launch at login, usage analytics), and About (version, update checks, project links) tabs; save edits with the pinned **Save changes** button. Alerts covers only global settings, so use `oct alert config ...` / `oct alert snooze ...` for provider-specific thresholds and snooze. See [docs/menubar-settings.md](menubar-settings.md) for per-tab details.

</details>

## 🧰 Manager Support Matrix

<details>
<summary><b>Open — detection strategy · install command · built-in use</b></summary>

| Manager | Detection strategy | Install path | Built-in use |
| --- | --- | --- | --- |
| `brew` | binary under `brew --prefix` / `brew list` | `brew upgrade <formula>` | Claude, Cursor, OpenCode, Codex when Homebrew-owned |
| `npm` | `npm prefix -g` / `npm list -g` | `npm install -g <package>` | default fallback for Claude, Command Code, OpenCode, Codex, Copilot |
| `pnpm` | `pnpm bin -g` / `pnpm list -g` | `pnpm add -g <package>` | provenance-based detection only |
| `yarn` | `yarn global bin` / `yarn global list` | `yarn global add <package>` | provenance-based detection only |
| `cargo` | `cargo:` package prefix / cargo bin path | `cargo install <crate> --locked` | explicit package override |
| `go-install` | `go:` package prefix / `go env GOPATH` bin path | `go install <package>@latest` | explicit package override |
| `pip` | `pip:` package prefix / `python3 -m site --user-base` bin path | `python3 -m pip install --upgrade <package>` | explicit package override |
| `cursor-native` | `cursor-agent` on `PATH` with an `update` subcommand | `cursor-agent update` | Cursor CLI when installed |
| `cursor-agent` | tool identity (`cursor-agent` / `cursor` / `agent`) | `curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsS https://cursor.com/install \| bash` | Cursor CLI when not installed |
| `antigravity-installer` | tool identity (`agy` / `antigravity`, legacy `gemini*`) | `curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL https://antigravity.google/cli/install.sh \| bash` | Antigravity CLI |

The built-in support matrix is regression-tested in `internal/update/manager_test.go` so manager fallback changes stay explicit.

</details>

## ✅ Requirements

- **Users**: Homebrew for agent-update support on macOS (Linux/Windows get the CLI features only)
- **Developers (build/test from source)**: **Go >= 1.25**

## 🚢 Release

- Primary binary distribution: GitHub Releases + `scripts/install.sh`
- Local release wrapper: `bash scripts/release-package.sh vX.Y.Z`
