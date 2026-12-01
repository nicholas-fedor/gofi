---
title: Troubleshooting
description: gofi doctor, the log, debug logging, and fixes for common problems
weight: 12
---

## gofi doctor

`gofi doctor` checks that gofi can run on this system:

```console
$ gofi doctor
ok    audio output  PipeWire, each track at its own rate, stereo, float32
ok    ffmpeg        /usr/bin/ffmpeg, resamples with soxr
warn  desktop       session bus, but no notification service
ok    keyring       Secret Service on the session bus
ok    yt-dlp        /usr/bin/yt-dlp 2026.08.19
ok    yt-dlp-ejs    0.8.0
ok    js runtime    deno 2.9.7, also node 24.21.0, bun 1.4.2 (newer than 1.3.14)
```

| Check        | `ok`                                                                                                                                                                  | Otherwise                                                                                                                                                                   |
|--------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| audio output | gofi opened the device and played a moment of silence, at your `audio.sample_rate`. For `auto`, it names PipeWire or PulseAudio when each track plays at its own rate | `FAIL` with the reason the device would not open                                                                                                                            |
| ffmpeg       | Where `ffmpeg` is, and whether it resamples with soxr                                                                                                                 | `warn  ffmpeg  not installed, so AAC, M4A, Opus and some radio stations will not play`                                                                                      |
| desktop      | The session bus, and which notification server answers                                                                                                                | `warn` with `session bus, but no notification service`, or `no session bus, so no media controls or notifications`. On macOS and Windows it reads `not used on this system` |
| keyring      | Which keyring answered: Secret Service on the session bus, the macOS Keychain or Windows Credential Manager                                                           | `FAIL` with the keyring's reason and `run gofi auth init --backend file to use an encrypted file instead`                                                                   |
| yt-dlp       | Where `yt-dlp` is, and its version                                                                                                                                    | `warn  yt-dlp  not installed, which YouTube needs`, or that it does not run                                                                                                 |
| yt-dlp-ejs   | The version of the challenge scripts yt-dlp loads. Only while yt-dlp is installed                                                                                     | `warn` when yt-dlp lists none                                                                                                                                               |
| js runtime   | The runtime yt-dlp uses for YouTube's challenges, then the others found                                                                                               | `warn` when none is installed or supported, or the one yt-dlp uses is newer than it supports                                                                                |

While gofi runs, with the TUI or as the background service, `gofi doctor` opens no second audio device. It asks the running gofi instead, and the audio output and ffmpeg lines show what that gofi plays with. The audio output line then ends in `in the running gofi`. Its ffmpeg can differ from the one your shell finds, since the background service has a PATH of its own.

A `FAIL` makes `gofi doctor` exit with status 1 and `gofi: some checks failed`. A `warn` is something gofi can run without, as it runs without [YouTube](/sources/youtube/#what-gofi-doctor-reports), whose checks are never more than a warning. With `secrets.backend` set to `file`, the keyring line reads `ok` and `not used, credentials are in the encrypted file`, and doctor does not ask the keyring. The keyring check reads only an item gofi never writes, so it reads no credential and writes nothing. On Linux, a locked keyring may ask you to unlock it when doctor checks it.

## The log

The TUI never writes to the terminal while it runs, so problems go to its log, `~/.local/state/gofi/gofi.log` on Linux. [Files and paths](/files/#logs) lists the other systems. Toasts point there with **Details in gofi.log**.

To see more, start gofi with debug logging, then follow the log from another terminal:

```bash
gofi --debug
tail -f ~/.local/state/gofi/gofi.log
```

Each line is JSON, with the level, the time and the message. URLs in network errors lose their query string and user info, so a log is safe to share. Read it before you attach it to a bug report all the same.

## Common problems

### No audio device

The TUI does not start, and gofi prints `open audio device:` with the reason and `(run gofi doctor)`. During playback, the **Audio device unavailable** toast means the device went away.

- On Linux, check that PulseAudio or PipeWire runs: `pactl info` should answer. Without a sound server, gofi uses ALSA directly.
- Run `gofi doctor`, which opens the device the same way and shows the full reason.
- Over SSH, gofi plays on the machine it runs on, which may have no sound device.

### A format or station does not play

The **ffmpeg not installed** toast, `× needs ffmpeg` in the Radio view, or `gofi doctor` warning about ffmpeg mean the track needs [ffmpeg](/playback/output/#formats-that-need-ffmpeg). Install it, make sure `ffmpeg` is on your `PATH`, and restart gofi, which looks for it when it starts. Run `gofi local scan` afterwards, since the scan skips the files that need ffmpeg while it is missing.

An [HLS station](/sources/radio/#hls-stations) that encrypts its segments or sends fragmented MP4 does not play, and one that sends AAC or MPEG-TS needs ffmpeg. A stream URL that is a plain M3U or PLS playlist link does not play either. Download the playlist and add it with `gofi radio import`, or Import M3U/PLS in the Radio view.

### A podcast episode starts from the beginning

An episode starts where it stopped only when it can open partway through: an MP3, a FLAC with a seek table or a WAV, from a host that answers byte range requests. Any other episode plays from its start. An episode you finished starts from its beginning too, and so does one you restart with `p` more than 3 seconds in. gofi saves the position every 10 seconds while an episode plays, and at once when you pause or leave it, so after a crash an episode can start up to 10 seconds before where you last heard it. See [How far you played](/sources/podcasts/#how-far-you-played).

### The keyring cannot be reached

```console
$ gofi auth status
backend  keyring
store    OS keyring
gofi: secret store unavailable: ...
```

The text after `unavailable:` comes from your system. On Linux, start or unlock your keyring, such as gnome-keyring, KWallet or KeePassXC, and check that `DBUS_SESSION_BUS_ADDRESS` is set in the terminal you run gofi from. Without a keyring, keep credentials in an encrypted file instead:

```bash
gofi auth init --backend file
```

The servers you added before the switch need signing in again. See [Security and privacy](/security/#without-a-keyring).

### The secrets file is locked or will not open

- `gofi: open secrets: wrong passphrase`: the passphrase does not match. gofi gives the TUI's prompts three tries.
- `gofi: open secrets: no secrets file (run gofi auth init --backend file)`: `secrets.backend` is `file`, but `secrets.age` is not in the data directory. Restore it from a backup, or create a new one and sign in to your servers again.
- **The secrets file is locked** in a TUI dialog, or servers that read `▲ sign in` after you skipped the passphrase: restart gofi and enter the passphrase when it starts.

### A server reads offline

`× offline` means the server did not answer, or answered with an error. Check that it runs and that its address is right with `gofi source test NAME`, then press `ctrl+r` in the TUI to browse it again. A search that times out leaves the server's status as it was.

### A server needs a sign-in

`▲ sign in`, `▲ not linked`, or a **needs sign in** toast mean the server refused gofi's stored credentials, or gofi could not read them. Sign in again from the [Sources view](/sources/#signing-in-again). If every server needs a sign-in at once, the keyring is probably unreachable: see [above](#the-keyring-cannot-be-reached).

### A music folder shows no tracks

- Check the folders gofi scans: `gofi config get local.paths`.
- Run `gofi local scan`, which prints how many tracks it found and the folders it could not find.
- Files in formats that need ffmpeg are skipped while ffmpeg is missing, and hidden files and folders are always skipped.
- A network share that is not mounted keeps its tracks, and the Local card reads `folder missing · tracks kept`. See [Shares that are not mounted](/sources/local/#shares-that-are-not-mounted).

### Changes to the music folders do not show

On a network share or a FUSE mount, gofi checks for changes every `local.poll_minutes`, 15 minutes by default, rather than seeing them at once. The same goes for every folder once the system's watch limit runs out, which on Linux is `fs.inotify.max_user_watches`. Raise the limit, lower `local.poll_minutes`, or run `gofi local scan`.

### No cover art

Covers show in the full and compact layouts, from 80×24, and need a terminal with 256 colours or truecolor. The mini player shows none. The Terminal theme shows none. A cover that failed to load is tried again after 30 seconds.

### Covers look blocky

gofi logs how it draws covers as it starts. Find the line in `~/.local/state/gofi/gofi.log`:

```sh
grep '"cover art"' ~/.local/state/gofi/gofi.log | tail -1
```

`protocol` is `kitty`, `sixel` or `blocks`, and `terminal` names the terminal that answered.

- Inside tmux, add `set -g allow-passthrough on` to your tmux configuration and start gofi again.
- In VS Code, turn on `terminal.integrated.enableImages` and open a new terminal.
- For a terminal gofi does not know, try `gofi config set ui.cover_art sixel`, or `kitty` for one that draws kitty graphics Unicode placeholders.

### Covers leave pictures behind or flicker

Set `gofi config set ui.cover_art blocks` and report the terminal and its version, as the log line names them.

### Media keys or notifications do nothing

They need Linux and a D-Bus session bus. `gofi doctor` shows whether gofi finds one, and `playerctl -l` should list `gofi` while it runs. See [Desktop integration](/desktop/).

### gofi says it is already running

Only one gofi runs per data directory. A second `gofi` opens the TUI of the [background service](/desktop/#opening-the-tui) when that is what runs. Next to a gofi that runs its own TUI, it prints `gofi: start player: already running (data directory ...)`. Use the [remote control commands](/remote-control/) to control the one that runs, or switch to its terminal. If no gofi runs and it still says so, check for a gofi in another terminal, a tmux session or another login, and for the [background service](/desktop/#background-service) with `systemctl --user status gofi`.

### Commands say gofi is not running

The playback commands need gofi to be running, with the TUI or as the [background service](/desktop/#background-service), and print `gofi: gofi is not running` otherwise. Each data directory has its own socket, so pass the same `--data-dir` to the commands as to the gofi you started. `gofi: socket path too long` means the socket's path is too long for a Unix socket. On Linux and macOS, gofi then puts the socket in `$TMPDIR/gofi-<uid>`, as [The socket](/remote-control/#the-socket) explains, so this shows only when that path is too long as well. On other systems, the folder that holds the socket has too long a path.

### The database was created by a newer gofi

After going back to an older version, gofi refuses the database with `database was created by a newer gofi`, rather than risk damaging it. Install the newer version again. The upgrade left a copy of the database from before it in the data directory, as `gofi.db.v<version>-<date and time>.bak`.

## Reporting a bug

Open an issue on [GitHub](https://github.com/nicholas-fedor/gofi/issues) with the output of `gofi version --verbose` and `gofi doctor`, your system, what you did, and the relevant lines of `gofi.log`. Report a security problem privately instead, as [SECURITY.md](https://github.com/nicholas-fedor/gofi/blob/main/SECURITY.md) explains.
