# Menubar Settings

[한국어](menubar-settings.ko.md)

Detailed behavior of the macOS menubar helper's Settings window. The README
covers the overview; this page keeps the per-tab details.

## Tabs and saving

| Tab | Contents |
| --- | --- |
| Providers | tool selection, execution order, installed versions, agent-update schedule, extra usage accounts |
| Display | provider accent colors, menu bar display, refresh rate |
| Alerts | global usage alert rules |
| Automation | session refresh schedule; General: launch at login, share usage analytics |
| About | app version, update checks, project links |

Edits persist when switching tabs and are saved with the pinned **Save changes**
button. There is no Terminal command-launching Tools tab; run those commands
directly with the `oct` CLI.

## Loading and feedback

While the initial configuration loads, a progress indicator appears in the
center of the Settings window. After loading, the success message fades out
after five seconds; errors remain visible. Messages appear below the tab content,
so they stay in view while it scrolls.

Closing the window keeps unsaved edits. When it opens again, settings you did not
touch follow the config file and your edits stay on top. A provider update keeps
running without the window, and its result shows when you open it again.

## Providers

Each provider is a tile; clicking it enables or disables the provider (saved with
**Save changes**). Tile order is the priority. The arrow buttons, update button and
npm link work on their own without toggling.

An enabled provider also shows the remaining share of every usage window from the
latest refresh (`Week` is the 7-day window), with the reset time on hover, and
one group per account when several accounts are configured. Without usage data
the tile shows the provider's status message. With no provider selected oct shows
no usage.

## Display

**Menu bar display** offers two choices, each drawn as a preview of the menu bar
with your current usage (sample data until the first refresh):

- **One provider** (default): a single provider's logo. Tiles under the cards
  choose which one, each provider tile showing its logo, name and remaining
  quota:
  - **Most used recently** (default): the provider whose weekly usage rose most
    over the last 24 hours. Only providers with a logo take part.
  - A provider tile: always that provider. A provider without a logo shows its
    initial letter. If its card is gone (the provider was disabled), the
    automatic choice is shown.
- **All providers**: one icon per provider with usage data, side by side in card
  order. A provider without a logo shows its initial letter.

The menu bar shows icons only, no text. Each icon is in its provider's color, and
the octagon outline around it is a gauge of the weekly remaining percentage, or of
the card's main quota when there is no weekly window (a plain solid frame when
neither is known). Turning provider accent colors off makes the icons monochrome.
When there is no provider to show, the default oct icon is used. The display
choice applies on **Save changes**; the provider choice under **One provider**
applies immediately.

## Alerts

Alerts exposes only safe global settings. Use `oct alert config ...` and
`oct alert snooze ...` for provider-specific thresholds or snooze controls.

Alert threshold sliders select 5% steps from 5% through 95%, then 99%. Select
"Use the same threshold for the 5-hour, weekly and monthly windows" to apply one Alert threshold to all
three windows; deselect it to edit only the three window-specific sliders. The
checkbox choice persists across launches, but resets if an external
configuration introduces divergent window values.

## Automation

A schedule that is on but looks broken shows why and what to do. **Launch at
login** applies immediately; turning it off leaves the running app open.

## Accounts

Providers includes an **Accounts** card for extra per-provider credential
directories (`accounts.<provider>` in the config, same as
`oct config account ...`). Supported providers are codex, kimi, qwen, and grok.
Add, edit (name or home directory), or remove rows in the draft and click
**Save changes**; removing an account only unregisters it from oct's config and
leaves its credential directory on disk. Reserved `key`/`env` account entries
are not shown or modified here. Rows already saved can open Terminal to
reconnect through `oct menubar reconnect <provider>:<name>` for codex, kimi,
and grok; unsaved rows enable reconnect only after Save.

## About and updates

About shows the running menubar app version and links to the GitHub repository
and sponsorship page. "Automatically check for updates" checks the same release
channel as the CLI (stable or beta) every 6 hours. "Check for updates" runs the
same check immediately and shows whether the app is current, has a newer
release, or failed to check. With "Automatically install updates" off, use the
update button to install an available release.
