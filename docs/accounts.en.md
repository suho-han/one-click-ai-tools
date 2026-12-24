# Managing accounts

[← README](../README.md)

## 👥 Multi-account (codex, kimi, qwen, grok)

If you hold several accounts for the same provider, register each account's credential directory so their usage shows up together.

1. Run `oct config`, choose **Add codex account…** and sign in. oct derives the account name from your email or asks for a name if the email is unavailable.
2. Press Enter on **Manage existing accounts (N)** and select an account. **Reconnect** signs you in again. **Disconnect** removes the registration from oct and leaves credential files on disk.

When you add a Codex account, oct lets you pick browser login (the default, `codex login`) or device auth (`codex login --device-auth`). On SSH or remote hosts where a browser callback cannot reach the machine, run `oct config --device-auth` to skip that prompt and use `codex login --device-auth`: enter the printed code on another device. The same flag applies to Reconnect, and `oct config account add` is unchanged — its hint names the command matching the method you chose.

Once registered, rows like `codex:work` or `kimi:personal` appear directly under the provider row in the `oct usage` table, and compact/statusline tokens get the alias's initial appended (`XW`, `KP`). Account rows show whenever their base row is shown, and they work as alert targets too — e.g. `oct alert config set-provider-threshold ... --provider codex:work`.

### Manage accounts from the CLI

```bash
oct config account add codex work                       # CLI: with just a name, ~/.codex-work is derived
oct config account add kimi personal ~/.kimi-code-alt   # or specify the home dir explicitly
oct config account list                                 # show registered accounts
oct config account remove codex work                    # unregister an account
```

You can also add, edit (name/home), or remove accounts in macOS menubar **Settings → Providers → Accounts**. Changes save with **Save changes**, and the reconnect button on a saved account opens Terminal login via `oct menubar reconnect <provider>:<name>` (`key`/`env` credential entries are not exposed in Settings and stay preserved).
