---
title: Settings
description: Every setting, its default, when a change takes effect, and how to change it from the shell or the TUI
weight: 8
---

gofi keeps its settings in its database, so there is no configuration file to edit. Change them with [`gofi config`](/cli-reference/config/), whether gofi runs or not, or in the TUI's Settings.

## Every setting

| Setting                                                               | Default   | Takes                                                                                                   | Takes effect      |
|-----------------------------------------------------------------------|-----------|---------------------------------------------------------------------------------------------------------|-------------------|
| [`audio.sample_rate`](/playback/output/#sample-rate)                  | `44100`   | `44100`, `48000` or `96000`: the output sample rate in Hz                                               | After a restart   |
| [`audio.replaygain`](/playback/replaygain/)                           | `off`     | `off`, `track`, `album`, or `auto` for album gain while the neighbouring tracks are from the same album | At once           |
| [`audio.replaygain_preamp`](/playback/replaygain/#fine-tuning)        | `0`       | Gain in dB, from -15 to 15, added to each track's ReplayGain                                            | At once           |
| [`audio.replaygain_clip`](/playback/replaygain/#fine-tuning)          | `true`    | Whether ReplayGain is lowered where it would make a track's peak clip                                   | At once           |
| [`audio.replaygain_fallback`](/playback/replaygain/#fine-tuning)      | `0`       | Gain in dB, from -15 to 15, of tracks without ReplayGain data                                           | At once           |
| [`library.paths`](/sources/local/#choosing-the-folders)               | none      | The folders scanned for music                                                                           | At once           |
| [`library.watch`](/sources/local/#turning-the-watcher-off)            | `true`    | Whether the running gofi watches the music folders for changes                                          | At once           |
| [`library.poll_minutes`](/sources/local/#keeping-the-library-current) | `15`      | Minutes between checks of a folder gofi cannot watch, such as on a share, from 1 to 1440                | At once           |
| [`search.local`](/sources/search/#which-sources-take-part)            | `true`    | Whether a search of every source includes the music folders                                             | At once           |
| [`ui.theme`](/themes/)                                                | `gofi`    | A theme family, such as `gofi` or `catppuccin`, or a single theme                                       | At once           |
| [`ui.appearance`](/themes/#choosing-a-theme)                          | `auto`    | `auto` to follow the terminal, `dark` or `light`                                                        | At once           |
| [`ui.mouse`](/tui/mouse/#turning-the-mouse-off)                       | `true`    | Whether gofi takes the mouse, or leaves it to the terminal's own selection                              | After a restart   |
| [`ui.first_run`](/getting-started/first-run/)                         | `true`    | Whether the Welcome screen shows while gofi has no music folders and no servers                         | At the next start |
| [`notifications.enabled`](/desktop/#notifications)                    | `true`    | Whether a desktop notification shows when the track changes                                             | At once           |
| [`secrets.backend`](/security/#using-the-encrypted-file)              | `keyring` | `keyring` or `file`: where credentials live. Set it with `gofi auth init`                               | After a restart   |
| [`scrobble.listenbrainz`](/scrobbling/#turning-services-off)          | `true`    | Whether plays go to ListenBrainz once it is linked                                                      | At once           |
| [`scrobble.lastfm`](/scrobbling/#turning-services-off)                | `true`    | Whether plays go to Last.fm once it is linked                                                           | At once           |
| [`scrobble.servers`](/scrobbling/#your-music-servers)                 | `true`    | Whether music servers hear of the plays of their own tracks                                             | At once           |

"At once" means a running gofi applies the change as soon as you make it, from `gofi config` in another terminal too.

## From the shell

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
audio.sample_rate          44100    default
audio.replaygain           off      default
audio.replaygain_preamp    0        default
audio.replaygain_clip      true     default
audio.replaygain_fallback  0        default
library.paths              (none)   default
library.watch              true     default
library.poll_minutes       15       default
search.local               true     default
ui.theme                   gofi     default
ui.appearance              auto     default
ui.mouse                   true     default
ui.first_run               true     default
notifications.enabled      true     default
secrets.backend            keyring  default
scrobble.listenbrainz      true     default
scrobble.lastfm            true     default
scrobble.servers           true     default
```

`gofi config set` takes one value, or for `library.paths` one argument per folder. Booleans take `true` or `false`. A negative number needs `--` before it, as in `gofi config set audio.replaygain_preamp -- -3`. A change that needs a restart says so:

```console
$ gofi config set audio.sample_rate 48000
audio.sample_rate = 48000 (takes effect after a restart)
```

An invalid value changes nothing and exits with status 1:

```console
$ gofi config set audio.sample_rate 12345
gofi: config set: set setting: invalid value: audio.sample_rate must be one of 44100, 48000, 96000
```

`gofi config reset KEY` restores one setting to its default, and `gofi config reset` with no key restores them all, printing each value it changed.

### Export and import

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
sample_rate = 44100

[library]
paths = []
poll_minutes = 15
watch = true

[notifications]
enabled = true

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
first_run = true
mouse = true
theme = 'gofi'
```

An import checks every value first, then applies them all at once, or none when one is invalid. A file can hold just the settings you want to change. Exports hold no credentials, so they are safe to keep with your dotfiles.

## In the TUI

`,` opens Settings on its Appearance section, where the theme list has focus. Esc goes back to the section list at the left, where `↑` and `↓` choose a section and `enter` or `→` opens it. Inside a section, `↑` and `↓` move between its rows, `←` and `→` change a choice or a number, `enter` takes the next choice or presses a button, and esc goes back to the list. Esc in the list closes Settings. A click on a section, a row, a choice, a stepper's arrow or a button does the same. A change is written at once, as `gofi config set` writes it, and the rows that say **Applies after a restart.** take effect at the next start.

| Section       | Rows                                                                                                                                                                                                                                            |
|---------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Playback      | `audio.sample_rate`, the output in use, `audio.replaygain`, `audio.replaygain_preamp` and `audio.replaygain_fallback` in steps of 0.5 dB, and `audio.replaygain_clip` as **Prevent clipping**                                                   |
| Library       | The music folders, each with how gofi keeps it current, **Add folder…**, **Rescan now**, **Remove** on the folder under the cursor, which asks first, then `library.watch`, `library.poll_minutes` and `search.local`                           |
| Appearance    | [`ui.theme` and `ui.appearance`](/themes/#choosing-a-theme), with `i` to import a theme                                                                                                                                                         |
| Sources       | Each source with its status and whether a search of every source asks it, which `←`, `→` and `enter` change, and **Open Sources view**                                                                                                          |
| Scrobbling    | **Link…** or **Unlink** for [ListenBrainz and Last.fm](/scrobbling/#from-the-tui), with each one's account and queued plays, `scrobble.listenbrainz`, `scrobble.lastfm` and `scrobble.servers`                                                  |
| Notifications | `notifications.enabled`, and the desktop as [`gofi doctor`](/cli-reference/doctor/) reports it, checked as the section first shows                                                                                                              |
| Advanced      | `ui.mouse`, where credentials are kept, which `gofi auth init` and the keyring dialog set, **Show the welcome again**, which turns `ui.first_run` back on and opens the Welcome screen, gofi's directories, and the log level gofi started with |

**Add folder…** asks for a folder, which can start with `~`, and adds it once it is there. **Rescan now** scans the music folders as [`gofi library scan`](/cli-reference/library/) does, and the Local card shows how far it has come. Removing a folder drops its tracks from the library when other folders are left to scan, and keeps them when it was the last one.

Besides Settings, the TUI changes a few settings as you use it:

| Setting                     | Changed by                                                                     |
|-----------------------------|--------------------------------------------------------------------------------|
| `ui.theme`, `ui.appearance` | The first run's theme picker                                                   |
| `library.paths`             | The first run's music folders, when you choose **Start**                       |
| `ui.first_run`              | **Start** or **Skip** on the first run, which turn it off                      |
| `search.local`              | `i` on the Local card in the Sources view                                      |
| `secrets.backend`           | **Encrypted file** in the No keyring available dialog, which sets it to `file` |

## Outside the database

Three options are not settings, because gofi needs them before it opens the database. They go on the command line, or in the environment:

| Flag          | Environment      | Does                                                                   |
|---------------|------------------|------------------------------------------------------------------------|
| `--data-dir`  | `GOFI_DATA_DIR`  | Uses another [data directory](/files/#another-data-directory)          |
| `--log-level` | `GOFI_LOG_LEVEL` | Sets the [log](/files/#logs) level: `debug`, `info`, `warn` or `error` |
| `--debug`     |                  | Logs at the debug level, as `--log-level debug` does                   |
