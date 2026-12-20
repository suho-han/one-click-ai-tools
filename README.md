<p align="center">
  <img src="https://github.com/suho-han/one-click-ai-tools/raw/main/docs/images/logo.svg" width="96" alt="oct logo">
</p>

<h1 align="center">one-click-ai-tools (oct)</h1>

<p align="center">
  <a href="https://suho-han.github.io/one-click-ai-tools/">Website</a> /
  <a href="https://suho-han.github.io/one-click-ai-tools/download.html">Download</a> /
  <a href="https://github.com/suho-han/one-click-ai-tools/releases">Releases</a>
</p>

<p align="center"><code>brew install suho-han/tap/oct</code></p>

<p align="center">
  <a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-yellow.svg?style=flat-square" alt="License: MIT"></a>
</p>

[한국어](docs/README.ko.md)

Use oct on macOS, Linux, or Windows to update AI coding CLIs like Claude Code, Codex, and Copilot together. Check remaining quota by account, schedule updates, and set usage alerts.

<p align="center">
  <img src="docs/images/menubar-popover.png" alt="oct menubar popover showing remaining quota per provider" width="440">
  <br><sub>macOS menubar popover — remaining quota and time to reset per provider (sample data)</sub>
</p>

## Install with a script

macOS/Linux — installs `oct` in `~/.local/bin` and updates your shell’s PATH if needed:

```bash
curl -fsSL https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.sh | sh
```

Windows (PowerShell) — downloads the release zip, verifies it, installs `oct.exe` in `%USERPROFILE%\.local\bin`, and adds it to your user PATH:

```powershell
irm https://raw.githubusercontent.com/suho-han/one-click-ai-tools/main/scripts/install.ps1 | iex
```

## Quick start

```bash
oct config                            # Choose tools and accounts
oct usage                             # Check usage by account
oct agent-update --dry-run --explain  # Preview the update plan
oct agent-update                      # Run updates
```

For a live view, run `oct monitor` in your terminal or `oct menubar` on macOS.

## Guides

- [Install options, supported tools, alerts, and scheduling](docs/guide.en.md)
- [Add or reconnect Codex accounts and sign in over SSH](docs/accounts.en.md)
- [macOS menubar settings](docs/menubar-settings.md) · [Usage JSON schema](docs/usage-json-schema.md)

Release builds enable pseudonymous analytics by default. Run `oct config set telemetry-enabled false` to opt out. [Data collection and feedback retention](docs/privacy.en.md)

[MIT](LICENSE) © Suho Han
