# Analytics and feedback

[← README](../README.md)

To opt out, run `oct config set telemetry-enabled false`, or turn off **Share usage analytics** under menubar Settings → Automation → General and press **Save**.

Release builds enable usage analytics by default. They send command names, execution source (CLI, menubar, or noninteractive), version, OS, device family, outcome, duration, explicitly selected providers, and a random installation ID. Each event also carries the CPU architecture, an ID for that one run, a schema version and a timestamp. The run that first shows the analytics notice sends nothing. Return visits are counted by installation, so this is **pseudonymous analytics, not complete anonymity**. Prompts, credentials, accounts, arguments and flag values, error text, quota or cost data, and file paths are not sent. Periodic menubar checks and background polling are excluded.

`DO_NOT_TRACK=1` (any value except `0`, `false`, `no` or `off`) or `OCT_TELEMETRY_ENABLED=false` also disables collection temporarily. Opting out does not delete previously stored records or the local installation ID at `~/.oct/telemetry/installation-id`; deleting that file creates a new ID on the next enabled run. Analytics records are retained for 90 days. IP addresses are not stored in analytics records or used for location inference, though network operators can observe the sending IP in transit.

## Feedback

`oct feedback` (Windows, macOS, Linux) takes only the recent part of the logs in `~/.oct/logs` (run history `oct-run.log`, scheduled-task logs, and menubar logs), masks home paths, user names, email addresses, API keys, and tokens, and compresses them into `~/.oct/feedback/oct-feedback-*.zip`. Before sending, it shows the list of included files and asks for confirmation (skip with `-y`). You choose the destination: the feedback server (private, `--to server`), a GitHub issue (**public**, `--to github`; if you are logged in with `gh`, the issue is created directly, otherwise a prefilled issue page opens and asks you to drag the zip in), or local save only (`--to file`). The message can be passed as an argument, with `-m`, or via stdin; with `--no-logs`, only the message is sent. Messages and zips sent to the server are retained for 90 days.

```bash
oct feedback                                         # enter message → choose destination → confirm
oct feedback -m "agent-update fails on npm" --to server
oct feedback -m "codex usage shows 0%" --to github
oct feedback --to file                               # create the zip only, do not send
```

`oct-run.log` records only the command name, exit code, duration, and error message of each oct run, locally (arguments and output excluded, up to about 2MB), and it is not sent anywhere automatically. Successful runs periodically invoked by the menubar and status bar are not recorded. It can be turned off with `OCT_RUN_LOG=0`.

Menubar **Settings → About → Project → Feedback** sends your text and the receipt time only when you click **Send feedback**. Submissions are not linked to installation IDs or accounts and are retained for 90 days. Feedback is separate from usage analytics opt-out; failed submissions are not retried automatically. Do not include passwords, API keys, or personal information.

The **Send feedback…** button on a menubar error goes to the same server. It opens a draft with the error and the oct and macOS versions, and nothing is sent until you click **Send**. The draft masks home paths, user names, email addresses, API keys, and tokens, but something may slip through, so check it before you send it.
