---
title: Settings
description: Every setting, its default, when a change takes effect, and how to change it from the shell or the TUI
weight: 3
---

gofi keeps its settings in its database, so there is no configuration file to edit. Change them with [`gofi config`](../../reference/cli-reference/config/), whether gofi runs or not, or in the TUI's Settings.

## Every Setting

| Setting                                                               | Default   | Takes                                                                                                                                                                | Takes effect      |
|-----------------------------------------------------------------------|-----------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------|-------------------|
| [`audio.sample_rate`](../playback/output/#sample-rate)                  | `auto`    | `auto`, or a rate in Hz: `44100`, `48000`, `88200`, `96000`, `176400` or `192000`. Auto plays each track at its own rate                                             | After a restart   |
| [`audio.replaygain`](../playback/replaygain/)                           | `off`     | `off`, `track`, `album`, or `auto` for album gain while the neighbouring tracks are from the same album                                                              | At once           |
| [`audio.replaygain_preamp`](../playback/replaygain/#fine-tuning)        | `0`       | Gain in dB, from -15 to 15, added to each track's ReplayGain                                                                                                         | At once           |
| [`audio.replaygain_clip`](../playback/replaygain/#fine-tuning)          | `true`    | Whether ReplayGain is lowered where it would make a track's peak clip                                                                                                | At once           |
| [`audio.replaygain_fallback`](../playback/replaygain/#fine-tuning)      | `0`       | Gain in dB, from -15 to 15, of tracks without ReplayGain data                                                                                                        | At once           |
| [`audio.equalizer`](../playback/equalizer/)                             | `false`   | Whether the equalizer is on                                                                                                                                          | At once           |
| [`audio.equalizer_preamp`](../playback/equalizer/#the-bands)            | `0`       | The equalizer's gain in dB of the whole sound, from -12 to 12                                                                                                        | At once           |
| [`audio.equalizer_<band>`](../playback/equalizer/#the-bands)            | `0`       | Each band's gain in dB, from -12 to 12. The bands are `31`, `63`, `125`, `250`, `500`, `1k`, `2k`, `4k`, `8k` and `16k`                                              | At once           |
| [`local.paths`](../../sources/local/#choosing-the-folders)                 | none      | The folders scanned for music                                                                                                                                        | At once           |
| [`local.watch`](../../sources/local/#turning-the-watcher-off)              | `true`    | Whether the running gofi watches the music folders for changes                                                                                                       | At once           |
| [`local.poll_minutes`](../../sources/local/#updating-the-library)          | `15`      | Minutes between checks of a folder gofi cannot watch, such as on a share, from 1 to 1440                                                                             | At once           |
| [`search.local`](../../sources/search/#which-sources-take-part)            | `true`    | Whether a search of every source includes the music folders                                                                                                          | At once           |
| [`library.articles`](../tui/library/#sorting)                           | `The El La Los Las Le Les Os As O A` | Leading words names without a sort tag sort without, apart by spaces, or empty for none                                       | At once           |
| [`ui.theme`](../themes/)                                                | `gofi`    | A theme family, such as `gofi` or `catppuccin`, or one theme                                                                                                       | At once           |
| [`ui.appearance`](../themes/#choosing-a-theme)                          | `auto`    | `auto` to follow the terminal, `dark` or `light`                                                                                                                     | At once           |
| [`ui.mouse`](../tui/mouse/#turning-the-mouse-off)                       | `true`    | Whether gofi takes the mouse, or leaves it to the terminal's own selection                                                                                           | After a restart   |
| [`ui.cover_art`](../tui/#cover-art)                                     | `auto`    | How covers draw: `auto`, `kitty`, `sixel` or `blocks`                                                                                                                | At once           |
| [`ui.motion`](../tui/help-and-toasts/#toasts)                            | `true`    | Whether the TUI animates, such as toasts sliding in. Off shows every change at once                                                                                   | At once           |
| [`ui.first_run`](../../getting-started/first-run/)                         | `true`    | Whether the Welcome screen shows while gofi has no music folders and no servers                                                                                      | At the next start |
| [`notifications.enabled`](../desktop/#notifications)                    | `true`    | Whether a desktop notification shows when the track changes                                                                                                          | At once           |
| [`desktop.tray`](../desktop/#tray-icon)                                 | `true`    | Whether gofi shows an icon with the player's controls in the system tray                                                                                             | At once           |
| [`desktop.autostart`](../desktop/#background-service)                   | `false`   | Whether gofi starts in the background when you log in, as its systemd user service                                                                                   | At once           |
| [`ui.q`](../tui/keys/)                                                  | `close`   | What `q` does: `close` closes the TUI and gofi keeps playing, `quit` quits gofi                                                                                      | At once           |
| [`ui.resume`](../desktop/#opening-the-tui)                              | `true`    | Whether the TUI of the background service opens as you left it, rather than afresh                                                                                   | At once           |
| [`desktop.terminal`](../desktop/#opening-the-tui)                       | none      | The terminal the tray icon and the widget open gofi in: none for your default, a terminal's desktop entry such as `kitty.desktop`, or a command such as `konsole -e` | At once           |
| [`secrets.backend`](../../reference/security/#using-the-encrypted-file)              | `keyring` | `keyring` or `file`: where credentials live. Set it with `gofi auth init`                                                                                            | After a restart   |
| [`scrobble.listenbrainz`](../scrobbling/#turning-services-off)          | `true`    | Whether plays go to ListenBrainz once it is linked                                                                                                                   | At once           |
| [`scrobble.lastfm`](../scrobbling/#turning-services-off)                | `true`    | Whether plays go to Last.fm once it is linked                                                                                                                        | At once           |
| [`scrobble.servers`](../scrobbling/#your-music-servers)                 | `true`    | Whether music servers hear of the plays of their own tracks                                                                                                          | At once           |
| [`radio.report_clicks`](../../sources/radio/#what-radio-browserinfo-sees)  | `true`    | Whether playing a station from radio-browser.info tells radio-browser.info it started                                                                                | At once           |
| [`podcasts.refresh_hours`](../../sources/podcasts/#refreshing)             | `6`       | Hours between refreshes of the podcasts' feeds while gofi runs, from 1 to 168                                                                                        | At once           |

"At once" means a running gofi applies the change as soon as you make it, from `gofi config` in another terminal too.

## From the Shell

```bash
gofi config list
gofi config get ui.theme
gofi config set audio.replaygain album
gofi config reset audio.replaygain
gofi config reset
```

`gofi config list` shows every setting, its value, and whether it is the default or set:

```console
$ gofi config list
audio.sample_rate          auto                                default
audio.replaygain           off                                 default
audio.replaygain_preamp    0                                   default
audio.replaygain_clip      true                                default
audio.replaygain_fallback  0                                   default
audio.equalizer            false                               default
audio.equalizer_preamp     0                                   default
audio.equalizer_31         0                                   default
audio.equalizer_63         0                                   default
audio.equalizer_125        0                                   default
audio.equalizer_250        0                                   default
audio.equalizer_500        0                                   default
audio.equalizer_1k         0                                   default
audio.equalizer_2k         0                                   default
audio.equalizer_4k         0                                   default
audio.equalizer_8k         0                                   default
audio.equalizer_16k        0                                   default
local.paths                (none)                              default
local.watch                true                                default
local.poll_minutes         15                                  default
search.local               true                                default
library.articles           The El La Los Las Le Les Os As O A  default
ui.theme                   gofi                                default
ui.appearance              auto                                default
ui.mouse                   true                                default
ui.cover_art               auto                                default
ui.motion                  true                                default
ui.first_run               true                                default
notifications.enabled      true                                default
desktop.tray               true                                default
desktop.autostart          false                               default
ui.q                       close                               default
ui.resume                  true                                default
desktop.terminal           (none)                              default
secrets.backend            keyring                             default
scrobble.listenbrainz      true                                default
scrobble.lastfm            true                                default
scrobble.servers           true                                default
radio.report_clicks        true                                default
podcasts.refresh_hours     6                                   default
```

`gofi config set` takes one value, or for `local.paths` one argument per folder. Booleans take `true` or `false`. A negative number needs `--` before it, as in `gofi config set audio.replaygain_preamp -- -3`. A change that needs a restart says so:

```console
$ gofi config set audio.sample_rate 48000
audio.sample_rate = 48000 (takes effect after a restart)
```

An invalid value changes nothing and exits with status 1:

```console
$ gofi config set audio.sample_rate 12345
gofi: config set: set setting: invalid value: audio.sample_rate must be one of auto, 44100, 48000, 88200, 96000, 176400, 192000
```

`gofi config reset KEY` restores one setting to its default, and `gofi config reset` with no key restores them all, printing each value it changed.

### Export and Import

`gofi config export` writes every setting as TOML, to a file or to standard output, and `gofi config import` applies a file written that way:

```bash
gofi config export settings.toml
gofi config import settings.toml
```

```toml
[audio]
replaygain = 'off'
replaygain_clip = true
replaygain_fallback = 0.0
replaygain_preamp = 0.0
sample_rate = 'auto'

[desktop]
autostart = false
terminal = ''
tray = true

[local]
paths = []
poll_minutes = 15
watch = true

[notifications]
enabled = true

[podcasts]
refresh_hours = 6

[radio]
report_clicks = true

[scrobble]
lastfm = true
listenbrainz = true
servers = true

[search]
local = true

[secrets]
backend = 'keyring'

[ui]
appearance = 'auto'
cover_art = 'auto'
first_run = true
motion = true
mouse = true
q = 'close'
resume = true
theme = 'gofi'
```

An import checks every value first, then applies them all at once, or none when one is invalid. A file can list only the settings you want to change. Exports contain no credentials, so they are safe to keep with your dotfiles. An import leaves out a `desktop.terminal` that holds a command rather than a terminal's desktop entry, and says so, since the tray icon and the widget run that command: set it in Settings › Desktop or with `gofi config set`.

## In the TUI

`,` opens the [Settings view](../tui/settings/), whose sections change most settings while gofi runs. A change is written at once, as `gofi config set` writes it, and the rows that say **Applies after a restart.** take effect at the next start.

| Section       | Settings                                                                                                                              |
|---------------|---------------------------------------------------------------------------------------------------------------------------------------|
| Playback      | `audio.sample_rate`, `audio.replaygain`, `audio.replaygain_preamp`, `audio.replaygain_clip` and `audio.replaygain_fallback`           |
| Library       | `local.paths`, with **Add folder…**, **Rescan now** and **Remove**, then `local.watch`, `local.poll_minutes`, `search.local` and `library.articles` |
| Appearance    | [`ui.theme` and `ui.appearance`](../themes/#choosing-a-theme)                                                                           |
| Sources       | Which sources a search of every source asks, `search.local` among them                                                                |
| Scrobbling    | [ListenBrainz and Last.fm links](../scrobbling/#from-the-tui), `scrobble.listenbrainz`, `scrobble.lastfm` and `scrobble.servers`        |
| Desktop       | `notifications.enabled`, `desktop.tray`, `desktop.autostart`, `ui.q`, `ui.resume` and `desktop.terminal`                              |
| Advanced      | `ui.mouse`, `ui.cover_art`, `ui.motion`, and **Show the welcome again**, which turns `ui.first_run` back on                           |

`secrets.backend` shows in Advanced, but only `gofi auth init` and the No keyring available dialog change it. `podcasts.refresh_hours` has no row, so set it from the shell.

Besides Settings, the TUI changes a few settings as you use it:

| Setting                     | Changed by                                                                     |
|-----------------------------|--------------------------------------------------------------------------------|
| `ui.theme`, `ui.appearance` | The first run's theme picker                                                   |
| `local.paths`               | The first run's music folders, when you choose **Start**                       |
| `ui.first_run`              | **Start** or **Skip** on the first run, which turn it off                      |
| `search.local`              | `i` on the Local card in the Sources view                                      |
| `secrets.backend`           | **Encrypted file** in the No keyring available dialog, which sets it to `file` |

## Outside the Database

The options below are not settings, because gofi needs them before it opens the database. They go on the command line, or in the environment:

| Flag          | Environment      | Does                                                                   |
|---------------|------------------|------------------------------------------------------------------------|
| `--data-dir`  | `GOFI_DATA_DIR`  | Uses another [data directory](../../reference/files/#another-data-directory)          |
| `--log-level` | `GOFI_LOG_LEVEL` | Sets the [log](../../reference/files/#logs) level: `debug`, `info`, `warn` or `error` |
| `--debug`     |                  | Logs at the debug level, as `--log-level debug` does                   |
