# Managing accounts

[← README](../README.md)

## 👥 Multi-account (codex, kimi, qwen, grok)

If you hold several accounts for the same provider, register each account's credential directory so their usage shows up together.

1. Run `oct config`, choose **Add codex account…** and sign in. oct derives the account name from your email or asks for a name if the email is unavailable.
2. Press Enter on **Manage existing accounts (N)** and select an account. **Reconnect** signs you in again. **Disconnect** removes the registration from oct and leaves credential files on disk.

### Codex sign-in and per-account usage

When you add a Codex account, oct lets you pick browser login (the default, `codex login`) or device auth (`codex login --device-auth`). On SSH or remote hosts where a browser callback cannot reach the machine, run `oct config --device-auth` to skip that prompt and use `codex login --device-auth`: enter the printed code on another device. The same flag applies to Reconnect, and `oct config account add` is unchanged — its hint names the command matching the method you chose.

Once registered, rows like `codex:work` and `codex:personal` replace the provider's default row in the `oct usage` table (a single account keeps the plain name `codex`), and compact/statusline tokens get the alias's initial appended (`XW`, `KP`). Turning the provider off hides its account rows, and they work as alert targets too — e.g. `oct alert config set-provider-threshold ... --provider codex:work`.

### Manage accounts from the CLI

```bash
oct config account add codex work                       # CLI: with just a name, ~/.codex-work is derived
oct config account add kimi personal ~/.kimi-code-alt   # or specify the home dir explicitly
oct config account list                                 # show registered accounts
oct config account remove codex work                    # unregister an account
```

You can also add, edit (name/home), or remove accounts in macOS menubar **Settings → Providers → Accounts**. Changes save with **Save changes**, and the reconnect button on a saved account opens Terminal login via `oct menubar reconnect <provider>:<name>` (`key`/`env` credential entries are not exposed in Settings and stay preserved).

## 🔑 Interactive API key management — `oct config`

API keys can be registered for `commandcode`, `kimi`, `zai`, `deepseek`, `openrouter`, `minimax`, `grok` and `copilot`. A key is stored in `~/.oct/config.yaml` under `provider_api_keys.<provider>` (`github_api_token` for Copilot). The order of precedence is **oct config → environment variable → provider file/CLI**.

```bash
oct config credential list [--json]              # key status and source (masked; alias: credentials)
oct config credential set <provider> [--stdin]   # add or replace a key (hidden input on a TTY)
oct config credential remove <provider>          # delete only the key stored in oct
oct config credential test <provider> [--json]   # try the usage API with it (15-second limit)
```

In the `oct config` screen, Command Code, Copilot, Kimi and MiniMax show a **🔑 API key** row under their tool row. deepseek, grok, openrouter and zai have no tool row and sit in the **API keys (N registered)…** group. Press Enter on a key row to add or replace, test, or remove the key.

<details>
<summary><b>🖥️ Example screen and detailed behavior</b></summary>

The 🔑 API key row appears only while its tool is checked. The **API keys (N registered)…** group is in alphabetical order, and its count covers only the keys in that group. Tool order is not affected.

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

**Set / replace key…** reads the key outside the screen with hidden input. **Test connection** shows its result on the provider row (`✓ · test ok 134ms` or `✗ · test failed: message`) and in one **Last test — …** line above the help; nothing is printed outside the screen. Failure messages have secrets removed, are cut to 40 characters on the row, and to the terminal width in the last-test line. That line stays for the session until another test replaces it; adding, replacing or removing a key only clears the row's own result. **Remove key** appears only when a key is stored in oct's config. Every action shows a result screen; Enter returns to the same provider row with the tool selection and the open groups unchanged. Key rows take no part in tool selection, select-all, ordering or the saved `enabled_tools`. **Confirm** saves the tool selection and cancelling does not (key changes already made are kept).

Keys are shown masked, and the registered count comes from a quick look at the config, environment and files. Copilot's `gh auth token` is checked by the connection test and `credential list`. When stdin is not a terminal, oct asks for keys with plain sequential prompts instead.

</details>

<details>
<summary><b>🔒 How keys are stored and masked</b></summary>

Files and temporary files are saved as 0600 and directories as 0700. A separate account home uses only that account's credentials. Lists show the last four characters of a long key, and `****` for keys of eight characters or fewer. After a key is removed, a value from the environment or a provider file can take effect again. `config list --json` and `config update --payload` never carry the secret.

</details>
