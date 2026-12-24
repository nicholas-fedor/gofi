---
title: Troubleshooting
description: Check your system, read the log, and fix common problems
weight: 3
---

## gofi doctor

`gofi doctor` checks what gofi needs on your system.

```console
$ gofi doctor
ok    audio output  PipeWire, each track at its own rate, stereo, float32
ok    ffmpeg        /usr/bin/ffmpeg, resamples with soxr
warn  desktop       session bus, but no notification service
ok    keyring       Secret Service on the session bus
ok    yt-dlp        not installed, optional
```

A `warn` turns off one feature. A `FAIL` needs fixing.

| Check                          | When it does not pass                                                                |
|--------------------------------|--------------------------------------------------------------------------------------|
| audio output                   | Run `pactl info` to check that PipeWire or PulseAudio runs                           |
| ffmpeg                         | Install it to play [more formats](../usage/audio/#formats)                           |
| desktop                        | Media keys do not work, or your terminal shows the notifications                     |
| keyring                        | Unlock your keyring or use an [encrypted file](../usage/credentials/#encrypted-file) |
| yt-dlp, yt-dlp-ejs, js runtime | Install or update what [yt-dlp needs](../usage/sources/youtube/#yt-dlp)              |

## The Log

An error message in gofi says what went wrong. `L` opens its details in Settings › Log. [Files and Paths](../usage/files/#log) lists where the log file is.

## Sound

### No Audio Device

gofi does not start without an audio device. Run `gofi doctor` for the reason. Over SSH, gofi plays on the remote machine. That machine may have no sound device.

### Changing the Volume Has Little Effect

A loudness normalizer undoes the change. Turn it off for gofi. Autogain in EasyEffects is one example.

### A Track or Station Does Not Play

It may need [ffmpeg](../usage/audio/#formats). Install it and restart gofi. Some radio streams are [not supported](../usage/sources/radio/#supported-streams).

When YouTube videos fail, install or update [yt-dlp](../usage/sources/youtube/#yt-dlp).

## Sources

### A Server Is Offline

Run `gofi source test NAME` for the reason. Then press `ctrl+r` in gofi to try again.

### Every Server Asks to Sign In

gofi cannot reach your keyring. Check it with `gofi auth status`. If you use an encrypted file, restart gofi and enter the passphrase.

`gofi: open secrets: no secrets file` means the encrypted file is missing. Restore it from a backup. You can also create a new one and sign in again.

### Forgotten Passphrase

gofi cannot recover the passphrase of an encrypted file. Start a new one:

1. Quit gofi.
2. Delete `secrets.age` from the [database directory](../usage/files/).
3. Run `gofi auth init --backend file`.
4. Sign in to your sources and scrobbling services again. Add private podcasts again too.

### Local Tracks Are Missing

- Check the folders with `gofi config get local.paths`.
- Run `gofi local scan`. It prints the folders and files it could not read.
- Install ffmpeg if the files need it.

### Changes to Local Files Do Not Show

gofi checks [network shares](../usage/sources/local/#network-shares) on a timer. On Linux, it does the same for local folders when the system runs out of file watches. Raise `fs.inotify.max_user_watches` or run `gofi local scan`.

## Display

### No Cover Art

Covers need a terminal of at least 80×24 with 256 colours. The mini player and the Terminal theme show none.

### Blocky Covers

Your terminal has no image support that gofi can use. Check the notes for tmux and VS Code under [Cover Art](../usage/tui/#cover-art).

### Flickering Covers

Draw covers with characters instead. Please report your terminal and its version.

```bash
gofi config set ui.cover_art blocks
```

## Startup and Desktop

### gofi Is Already Running

Only one gofi can run at a time. Look for it in another terminal or a tmux session. `systemctl --user status gofi` shows whether the background service runs.

### gofi Is Not Running

Playback commands need a running gofi. If you started it with `--data-dir`, pass the same directory to the command.

### The Background Service Does Not Start

`systemctl --user status gofi` shows the reason. Some systems need changes to the [service sandbox](../usage/service/#service-sandbox).

### Notifications Do Not Show

On Linux, run `gofi doctor` to check for a notification service.

When your terminal shows the notifications:

- Switch to another window. gofi sends none while the terminal has focus.
- Check the [setup your terminal needs](../usage/desktop/#notifications).
- Allow notifications from the terminal in your system's settings.

### Database From a Newer Version

An older gofi cannot open a database that a newer one upgraded. Install the newer version again or restore the [backup](../usage/files/#database) from before the upgrade.

## Reporting a Bug

Open an issue on [GitHub](https://github.com/nicholas-fedor/gofi/issues) with:

- What you did and what happened
- Your system
- The output of `gofi version --verbose` and `gofi doctor`
- The related lines of the log

Report a security problem [privately](https://github.com/nicholas-fedor/gofi/security/advisories/new) instead.
