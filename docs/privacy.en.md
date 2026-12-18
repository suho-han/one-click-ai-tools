# Analytics and feedback

[← README](../README.en.md)

To opt out, run `oct config set telemetry-enabled false`, or turn off **Share usage analytics** under menubar Settings → Automation → General and press **Save**.

Release builds enable usage analytics by default. They send command names, execution source (CLI, menubar, or noninteractive), version, OS, device family, outcome, duration, explicitly selected providers, and a random installation ID. Return visits are counted by installation, so this is **pseudonymous analytics, not complete anonymity**. Prompts, credentials, accounts, arguments and flag values, error text, quota or cost data, and file paths are not sent. Periodic menubar checks and background polling are excluded.

`DO_NOT_TRACK=1` or `OCT_TELEMETRY_ENABLED=false` also disables collection temporarily. Opting out does not delete previously stored records or the local installation ID at `~/.oct/telemetry/installation-id`; deleting that file creates a new ID on the next enabled run. Analytics records are retained for 90 days. IP addresses are not stored in analytics records or used for location inference, though network operators can observe the sending IP in transit.

## Feedback

Menubar **Settings → About → Project → Feedback** sends your text and the receipt time only when you click **Send feedback**. Submissions are not linked to installation IDs or accounts and are retained for 90 days. Feedback is separate from usage analytics opt-out; failed submissions are not retried automatically. Do not include passwords, API keys, or personal information.
