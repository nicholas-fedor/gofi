---
title: Settings
description: Every setting and its default
weight: 31
---

Press `,` to change settings in gofi. You can also use the shell.

```bash
gofi config list
gofi config set audio.replaygain album
gofi config reset audio.replaygain
gofi config reset
```

Changes apply at once unless the setting says **Restart**. gofi has no configuration file.

## Audio

| Setting                     | Default | Description                                                                         |
|-----------------------------|---------|-------------------------------------------------------------------------------------|
| `audio.sample_rate`         | `auto`  | `auto`, `44100`, `48000`, `88200`, `96000`, `176400`, or `192000`. **Restart**       |
| `audio.replaygain`          | `off`   | `off`, `track`, `album`, or `auto`. See [ReplayGain](../audio/#replaygain)           |
| `audio.replaygain_preamp`   | `0`     | -15 to 15 dB                                                                        |
| `audio.replaygain_fallback` | `0`     | -15 to 15 dB                                                                        |
| `audio.replaygain_clip`     | `true`  | Prevent clipping                                                                    |
| `audio.equalizer`           | `false` | Turn on the [equalizer](../audio/#equalizer)                                        |
| `audio.equalizer_preamp`    | `0`     | -12 to 12 dB                                                                        |
| `audio.equalizer_<band>`    | `0`     | -12 to 12 dB. Bands: `31`, `63`, `125`, `250`, `500`, `1k`, `2k`, `4k`, `8k`, `16k` |

## Library

| Setting                  | Default                              | Description                                                 |
|--------------------------|--------------------------------------|-------------------------------------------------------------|
| `local.paths`            | none                                 | [Music folders](../sources/local/#choosing-folders)         |
| `local.watch`            | `true`                               | Watch the folders for changes                               |
| `local.poll_minutes`     | `15`                                 | Minutes between checks of network shares. 1 to 1440         |
| `library.articles`       | `The El La Los Las Le Les Os As O A` | Leading words to ignore when [sorting](../library/#sorting) |
| `search.local`           | `true`                               | Include local files in searches                             |
| `podcasts.refresh_hours` | `6`                                  | Hours between podcast updates. 1 to 168                     |

## Interface

| Setting         | Default | Description                                                                      |
|-----------------|---------|----------------------------------------------------------------------------------|
| `ui.theme`      | `gofi`  | A [theme](../themes/) or theme family                                            |
| `ui.appearance` | `auto`  | `auto`, `dark`, or `light`                                                        |
| `ui.cover_art`  | `auto`  | `auto`, `kitty`, `sixel`, or `blocks`. See [Cover Art](../tui/#cover-art)         |
| `ui.motion`     | `true`  | Animate the interface                                                            |
| `ui.mouse`      | `true`  | Use the mouse. **Restart**                                                       |
| `ui.q`          | `close` | Whether `q` closes the background service's TUI or quits gofi. `close` or `quit` |
| `ui.resume`     | `true`  | Reopen the background service's TUI as you left it                               |
| `ui.first_run`  | `true`  | Show the Welcome screen while gofi has no folders or servers                     |

## Desktop

| Setting                 | Default | Description                                                                                          |
|-------------------------|---------|------------------------------------------------------------------------------------------------------|
| `notifications.enabled` | `true`  | Notify when the track changes                                                                        |
| `desktop.tray`          | `true`  | Show the tray icon                                                                                   |
| `desktop.autostart`     | `false` | Start the [background service](../service/) at login                                                 |
| `desktop.terminal`      | none    | The terminal that opens gofi from the desktop. Use a command or a desktop entry like `kitty.desktop` |

## Services

| Setting                 | Default   | Description                                                                                   |
|-------------------------|-----------|-----------------------------------------------------------------------------------------------|
| `scrobble.listenbrainz` | `true`    | Send plays to ListenBrainz once it is linked                                                  |
| `scrobble.lastfm`       | `true`    | Send plays to Last.fm once it is linked                                                       |
| `scrobble.servers`      | `true`    | Report plays to your music servers                                                            |
| `radio.report_clicks`   | `true`    | Report plays to [radio-browser.info](../sources/radio/#play-reports)                          |
| `secrets.backend`       | `keyring` | Where [credentials](../credentials/) are stored. Change it with `gofi auth init`. **Restart** |

## Export and Import

```bash
gofi config export settings.toml
gofi config import settings.toml
```

The file is TOML and contains no credentials. It can list only the settings you want to change.

## Launch Options

| Flag          | Environment      | Does                                                           |
|---------------|------------------|----------------------------------------------------------------|
| `--data-dir`  | `GOFI_DATA_DIR`  | Use another [data directory](../files/#another-data-directory) |
| `--log-level` | `GOFI_LOG_LEVEL` | Set the log level: `debug`, `info`, `warn`, or `error`          |
| `--debug`     |                  | Same as `--log-level debug`                                    |
