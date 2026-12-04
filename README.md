<!-- markdownlint-disable -->

<p align="center">
  <img src=".github/assets/logo.svg" alt="gofi logo" width="128"/>
</p>

<h1 align="center">gofi</h1>

<p align="center">
  <em>A terminal music player.</em>
</p>

<!-- markdownlint-enable -->

gofi plays your local music, your Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube and SoundCloud from one terminal window. Local files are indexed into a small database. Servers are browsed live, and a search asks every source at once.

**Documentation: [gofi.nickfedor.com](https://gofi.nickfedor.com/)**

## Contents

- [Contents](#contents)
- [Features](#features)
- [Requirements](#requirements)
- [Install](#install)
  - [Release archives](#release-archives)
  - [Linux packages](#linux-packages)
  - [Verify a download](#verify-a-download)
  - [Go](#go)
  - [From source](#from-source)
- [Quick start](#quick-start)
- [Remote control](#remote-control)
- [Configuration](#configuration)
  - [Files](#files)
  - [Credentials](#credentials)
  - [Scrobbling](#scrobbling)
  - [Themes](#themes)
- [Key bindings](#key-bindings)
- [Documentation](#documentation)
- [License](#license)

## Features

- **Local files**, indexed from your music folders. MP3, MP2 (`.mp2` and `.mpa`), FLAC, Ogg Vorbis (`.ogg` and `.oga`) and WAV play natively. AAC and ALAC (`.m4a`, `.m4b`, `.mp4` and `.aac`), Opus, WebM, Matroska audio (`.mka`), WMA, AIFF, APE and WavPack play through ffmpeg when it is installed.
- **Navidrome and other Subsonic servers, Jellyfin and Plex**, browsed live, one source at a time, without copying their libraries.
- **Internet radio**, Icecast, Shoutcast and HLS stations alike, with the station's current title. Find stations on radio-browser.info, or import M3U and PLS playlists, in the TUI's Radio view or from the shell.
- **YouTube and SoundCloud**, browsed live with your own account. YouTube plays through your yt-dlp, signed in with your browser's cookies or a Google account. SoundCloud signs in with an app you register with it.
- **Podcasts** from their RSS or Atom feeds, refreshed while gofi runs, with each episode resuming where it stopped, and OPML import and export. A private feed's URL, such as a Patreon or Substack one, lives in the secrets store.
- **Parallel search** across every source, with the results grouped by source. Any source can sit out of search.
- **Cover art** from tags, folder images, servers and radio stations, cached on disk and drawn in the full layout at the terminal's own resolution with kitty graphics or sixel, or as half blocks where the terminal has neither.
- **Remote control** from the shell with `gofi play`, `gofi status` and friends, and **MPRIS** media controls and desktop notifications on Linux.
- **Scrobbling** to ListenBrainz, Last.fm (with your own API account) and the music servers, with an offline queue.
- **ReplayGain** by track, by album, or by album whenever the track before or after in play order is from the same album, from tags and from the servers.
- **25 built-in themes**, including a Terminal (ANSI) theme that uses your terminal's own colours. Import Ghostty, base16, base24 and gofi themes.
- **Credentials only in the OS keyring**, or in an encrypted file you choose. Passwords are never stored.
- **Layouts** for every terminal size, from a mini player at 30×5 to a full layout with an Up next panel at 180 columns, with mouse support.
- One binary, built without cgo, for Linux, macOS and Windows on amd64 and arm64.

## Requirements

- **Audio on Linux:** PulseAudio, or PipeWire through its PulseAudio server (`pipewire-pulse`). Without either, gofi uses ALSA through `libasound.so.2`. macOS and Windows need nothing extra.
- **ffmpeg (optional):** only for the formats listed above that gofi does not decode itself, and for AAC, M4A, Opus and WebM radio streams, AAC over HLS included.
- **A keyring (optional):** the Secret Service (gnome-keyring, KWallet or KeePassXC) on Linux, the Keychain on macOS, or the Credential Manager on Windows. Without one, you can keep credentials in a passphrase-protected file instead.
- **A terminal with 256 colours or truecolor** to see cover art, and kitty graphics or sixel to see it sharp: kitty, Ghostty, Konsole, WezTerm, or VS Code with `terminal.integrated.enableImages` on.

`gofi doctor` checks the audio output, ffmpeg, the desktop integration and the keyring:

```bash
gofi doctor
```

## Install

### Release archives

Download the archive for your system from the [releases page](https://github.com/nicholas-fedor/gofi/releases/latest), extract it, and put `gofi` (or `gofi.exe`) on your `PATH`.

| System  | Archive                                 |
|---------|-----------------------------------------|
| Linux   | `gofi_linux_amd64_<version>.tar.gz`     |
| Linux   | `gofi_linux_arm64v8_<version>.tar.gz`   |
| macOS   | `gofi_macOS_universal_<version>.tar.gz` |
| Windows | `gofi_windows_amd64_<version>.zip`      |
| Windows | `gofi_windows_arm64v8_<version>.zip`    |

The macOS archive holds one universal binary for Intel and Apple silicon. The Linux archives also carry, under `lib/` and `share/`, the systemd user service, the D-Bus activation file, the app entry, the icons and the KDE Plasma widget, laid out as under `/usr`.

### Linux packages

Releases attach `.deb`, `.rpm`, `.apk` and Arch packages for amd64 and arm64. Download the one for your distribution, then install it from the directory you saved it in. Besides the binary, each installs the app entry, the icon and the D-Bus activation file, and each but Alpine's the systemd user service.

Debian, Ubuntu:

```bash
sudo dpkg -i gofi_linux_*.deb
```

Fedora, RHEL, openSUSE:

```bash
sudo rpm -Uvh gofi_linux_*.rpm
```

Alpine:

```bash
sudo apk add --allow-untrusted gofi_linux_*.apk
```

Arch, Manjaro:

```bash
sudo pacman -U gofi_linux_*.pkg.tar.zst
```

The `.deb` and `.rpm` packages suggest ffmpeg. On KDE Plasma 6, the `gofi-plasma-widget` package adds the Plasma widget. It fits every architecture, needs `gofi` and Plasma, and installs the same way.

### Verify a download

Each release's `checksums.txt` is signed with Sigstore keyless signing, and every file has a build provenance attestation. Check the signature of `checksums.txt`, then the checksum of your download:

```bash
cosign verify-blob \
  --bundle checksums.txt.sig \
  --certificate-identity-regexp '^https://github.com/nicholas-fedor/gofi/' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

Or check the provenance with the GitHub CLI:

```bash
gh attestation verify gofi_linux_amd64_<version>.tar.gz --repo nicholas-fedor/gofi
```

Each archive also has an SPDX software bill of materials (`<archive>.sbom.json`).

### Go

Requires Go 1.27.3 or later.

```bash
go install github.com/nicholas-fedor/gofi@latest
```

This installs the binary alone, without the background service, the app entry, the icon or the Plasma widget.

### From source

Requires Go 1.27.3 or later and [Task](https://taskfile.dev).

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task install
```

On Linux, `task install` also installs the app entry, the icon and the D-Bus activation file for your user, the systemd user service when systemd runs your session, and the Plasma widget when KDE Plasma 6 is installed. `task build` builds `./bin/gofi` instead.

## Quick start

1. Start gofi:

    ```bash
    gofi
    ```

2. The first run opens the **Welcome** screen. It offers your music folder (add more with **+ add folder**), the servers to add (**+ Jellyfin**, **+ Navidrome**, **+ Plex**, **+ Radio**) and a theme. **Start** saves the folders and the theme, scans the folders and opens the library. **Skip** puts back the theme you started with and goes straight to the library.
3. Press `1` to `6` for Artists, Albums, Tracks, Queue, Radio and Sources, `enter` to play, and `?` for the main keys.

Servers can be added later from the command line while gofi is closed, and stations whether it runs or not:

```bash
gofi source add subsonic home https://music.example.com --user you
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
gofi source add plex den
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio search groove salad
gofi radio add --from-browser 960e57c5
gofi podcast add https://feeds.example.com/song-exploder.xml
gofi podcast add -
```

`gofi radio search` finds stations on radio-browser.info, and `--from-browser` adds one by the ID the search shows. Each play of a station added that way tells radio-browser.info that it started, until `gofi config set radio.report_clicks false` turns that off. A station's address can be its stream or its HLS playlist (`.m3u8`). gofi plays HLS stations whose segments are MP3, AAC or AAC in MPEG-TS, and refuses encrypted streams and fragmented MP4 segments.

A private podcast feed, such as a Patreon, Supercast or Substack one, carries its token in its URL. `gofi podcast add -` asks for the URL without showing it, so it stays out of your shell history, and keeps it in the secrets store, while the database keeps the address without the token and no address of the episodes' audio. A URL with a user name or a query string is private, and `--private` marks one whose token is in its path. `gofi podcast add URL` refuses a private URL, and a private feed is added with gofi closed. `gofi podcast export` leaves the private feeds out unless you pass `--with-credentials`. [SECURITY.md](SECURITY.md#private-podcast-feeds) has the details, including what backups from before private feeds still hold.

In the TUI, the Sources view (`7`) adds Jellyfin, Navidrome and other Subsonic servers, and Plex: `n`, or **+ Add source** in the sidebar or the panel's border, opens the add source menu. The Plex command prints a link that approves gofi on plex.tv, and Jellyfin's `--quick-connect` prints a code to approve in Jellyfin, so gofi never sees those passwords. A Subsonic password is turned into a salted token at once and is never stored.

To add music folders later, set them. A running gofi scans them at once, and a closed one when it next starts:

```bash
gofi config set local.paths ~/Music /mnt/music
```

`gofi local scan` indexes them at once, whether gofi runs or not.

While gofi runs, it rescans the folders in `local.paths` once it starts and watches them for changes, so music you add, change or remove shows within a few seconds, and the Local card in the Sources view reads `watching for changes`. With `local.paths` empty, gofi watches your system's music folder, the one `gofi local scan` then indexes. On Linux, gofi tells a folder on a network share, such as NFS or SMB, or one mounted through FUSE, from a local one. Such a folder raises no events for changes made on other machines, so gofi checks it every 15 minutes instead, or as often as `local.poll_minutes` says, and the card reads `checking every 15 min`. On other systems, gofi watches every folder. gofi checks a folder on that timer, too, when it cannot watch it, such as when the system's watch limit runs out, which on Linux is `fs.inotify.max_user_watches`. A music folder that is not there, or that is empty while gofi holds its tracks, as the mount point of a share that is not mounted is, keeps its tracks, and the card reads `folder missing · tracks kept`. gofi checks it on the timer until it holds files again, then watches or checks it as its file system allows and rescans it. With `gofi config set local.watch false`, gofi rescans the folders only when it starts, when `local.paths` changes and when you run `gofi local scan`, and checks no folder on the timer.

## Remote control

While gofi runs, these commands control it from another terminal:

| Command                                               | Does                                                                           |
|-------------------------------------------------------|--------------------------------------------------------------------------------|
| `gofi play [PATH...]`                                 | Plays files and folders, replacing the queue, or resumes                       |
| `gofi pause`, `gofi resume`, `gofi toggle`            | Pauses or resumes playback                                                     |
| `gofi stop`                                           | Stops playback and keeps the queue                                             |
| `gofi next`, `gofi prev`                              | Skips forward or back                                                          |
| `gofi seek 1:30`, `gofi seek +10s`                    | Seeks to a position or by an offset                                            |
| `gofi volume 70`, `gofi volume +5`                    | Sets or changes the volume in percent                                          |
| `gofi repeat off\|all\|one`, `gofi shuffle [on\|off]` | Sets the repeat and shuffle modes                                              |
| `gofi status [--json] [--follow]`                     | Shows what is playing, once or as it changes                                   |
| `gofi queue`                                          | Lists the queue, with `add`, `remove`, `jump`, `move`, `clear` and `reshuffle` |
| `gofi radio play NAME`                                | Plays a saved station                                                          |
| `gofi podcast play NAME... [--episode N]`             | Plays an episode from where it stopped, the newest one in progress by default  |

`gofi config`, `gofi source search`, `gofi radio add|import|remove`, `gofi podcast add|import|refresh|remove` and `gofi local scan` also work while gofi runs, and the running gofi takes the change, except that a private podcast feed's URL never crosses gofi's socket, so add or import a private feed with gofi closed. `gofi radio search` and `gofi radio browse` ask radio-browser.info themselves, with gofi running or not. `gofi source add` and `gofi source remove` handle credentials, which never cross gofi's socket, so add and remove sources from the running gofi's Sources view, or close gofi first. `gofi source list`, `gofi source test`, `gofi radio list`, `gofi podcast list|episodes|export`, `gofi local search`, `gofi scrobble status` and `gofi auth status` only read, so they read the database themselves, alongside the running gofi or not. After an upgrade, they refuse to read the database until gofi upgrades it, so start gofi, or restart it if it still runs. `gofi source test` opens the secrets store itself too, asking for the secrets file's passphrase when your credentials live there, and keeps nothing it reads. `gofi scrobble listenbrainz login`, `gofi scrobble lastfm login`, `gofi scrobble logout` and `gofi auth init` change credentials or the database themselves, so they need gofi to be closed.

On Linux, gofi is also an MPRIS player named `gofi`, so desktop media controls and `playerctl -p gofi` work.

## Configuration

Settings live in gofi's database. Change them with `gofi config`, or in the TUI's Settings (`,`), whose sections change all but `secrets.backend` and `podcasts.refresh_hours`:

```bash
gofi config list
gofi config get ui.theme
gofi config set audio.replaygain album
gofi config reset audio.replaygain
gofi config export settings.toml
gofi config import settings.toml
```

| Setting                     | Default   | Meaning                                                                                                    |
|-----------------------------|-----------|------------------------------------------------------------------------------------------------------------|
| `audio.sample_rate`         | `auto`    | Output sample rate: auto plays each track at its own rate, or a rate from 44100 to 192000 Hz               |
| `audio.replaygain`          | `off`     | ReplayGain: off, track, album, or auto for album gain while a neighbour in play order is on the same album |
| `audio.replaygain_preamp`   | `0`       | Gain in dB added to each track's ReplayGain, from -15 to 15                                                |
| `audio.replaygain_clip`     | `true`    | Lowers ReplayGain where it would make a track's peak clip                                                  |
| `audio.replaygain_fallback` | `0`       | Gain in dB of tracks without ReplayGain data, from -15 to 15                                               |
| `local.paths`               | `[]`      | Folders scanned for music                                                                                  |
| `local.watch`               | `true`    | Whether the running gofi watches the music folders for changes                                             |
| `local.poll_minutes`        | `15`      | Minutes between checks of a folder gofi cannot watch, such as a share, 1 to 1440                           |
| `search.local`              | `true`    | Whether a search of every source includes the music folders                                                |
| `ui.theme`                  | `gofi`    | Theme family, such as `gofi` or `catppuccin`, or a single theme                                            |
| `ui.appearance`             | `auto`    | Dark or light variant, or auto to follow the terminal                                                      |
| `ui.mouse`                  | `true`    | Whether gofi takes the mouse, or leaves it to the terminal's own selection                                 |
| `ui.cover_art`              | `auto`    | How covers draw: `auto`, `kitty`, `sixel` or `blocks`                                                      |
| `ui.first_run`              | `true`    | Whether the Welcome screen shows while gofi has no music folders and no servers                            |
| `notifications.enabled`     | `true`    | Whether a desktop notification shows when the track changes                                                |
| `secrets.backend`           | `keyring` | Where credentials live: `keyring` or `file`, set with `gofi auth init`                                     |
| `scrobble.listenbrainz`     | `true`    | Whether plays go to ListenBrainz once linked                                                               |
| `scrobble.lastfm`           | `true`    | Whether plays go to Last.fm once linked                                                                    |
| `scrobble.servers`          | `true`    | Whether music servers hear of the plays of their own tracks                                                |
| `radio.report_clicks`       | `true`    | Whether playing a station from radio-browser.info tells radio-browser.info it started                      |
| `podcasts.refresh_hours`    | `6`       | Hours between refreshes of the podcasts' feeds while gofi runs, 1 to 168                                   |

`gofi config set` says when a change takes effect only after gofi restarts.

### Files

gofi keeps its files in the XDG base directories. On Linux these are:

| Directory               | Default                | Holds                                                                                                                                                      |
|-------------------------|------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `$XDG_DATA_HOME/gofi`   | `~/.local/share/gofi`  | The database `gofi.db` with its WAL and shared-memory files, the backups taken before a migration, the lock `gofi.lock`, and `secrets.age` if you chose it |
| `$XDG_CONFIG_HOME/gofi` | `~/.config/gofi`       | Imported themes, in `themes/`                                                                                                                              |
| `$XDG_CACHE_HOME/gofi`  | `~/.cache/gofi`        | Cover art in `art/`, and the station IDs of the last radio-browser.info search in `radio-search.json`                                                      |
| `$XDG_STATE_HOME/gofi`  | `~/.local/state/gofi`  | The log, `gofi.log`, and the one before it, `gofi.log.1`                                                                                                   |
| `$XDG_RUNTIME_DIR/gofi` | `/run/user/<uid>/gofi` | The remote control socket                                                                                                                                  |

On macOS, the data, config and state directories and the socket share `~/Library/Application Support/gofi`, and the cache is `~/Library/Caches/gofi`. On Windows they share `%LOCALAPPDATA%\gofi`, and the cache is `%LOCALAPPDATA%\cache\gofi`. `--data-dir` (or `GOFI_DATA_DIR`) moves the data directory, and `--log-level` (or `GOFI_LOG_LEVEL`) sets the log level to `debug`, `info`, `warn` or `error`. `--debug` is short for `--log-level debug`, and a `--log-level` given with it wins. The TUI logs to `gofi.log` rather than the terminal, so look there when something goes wrong. When gofi starts with a log over 5 MiB, it moves that log to `gofi.log.1`.

### Credentials

gofi stores credentials only in the OS keyring, or in an age-encrypted file protected by a passphrase. It never falls back to plaintext.

```bash
gofi auth status
gofi auth init --backend file
```

With the encrypted file, gofi asks for the passphrase the first time a run needs a credential. If the TUI finds no keyring when you add a server or sign in to one again, it offers the encrypted file. [SECURITY.md](SECURITY.md) lists exactly what is stored.

### Scrobbling

```bash
gofi scrobble listenbrainz login
gofi scrobble lastfm login
gofi scrobble status
```

ListenBrainz asks for the user token from listenbrainz.org/settings. Last.fm asks for the API key and shared secret of your own API account from last.fm/api/account/create, then for your approval on last.fm. A play counts once it has played for 30 seconds and for half the track or 4 minutes, whichever comes first.

### Themes

Pick a theme in Settings (`,`), or set `ui.theme`. The [Themes](https://gofi.nickfedor.com/themes/) page of the user guide lists the built-in themes and explains importing your own.

## Key bindings

Press `?` in gofi for the main keys. This table also has a few that the overlay leaves out, such as `o`, `,`, `f` and the `shift` seek.

| Key               | Action                                                                                        |
|-------------------|-----------------------------------------------------------------------------------------------|
| `1` to `7`        | Artists, Albums, Tracks, Playlists, Queue, Radio, Sources                                     |
| `o`               | Now playing                                                                                   |
| `,`               | Settings                                                                                      |
| `/`               | Search every source                                                                           |
| `f`               | Find in this list, in its source alone, on Albums, Artists and Tracks                         |
| `ctrl+s`, `[` `]` | Choose the source to browse, on Albums, Artists and Tracks                                    |
| `ctrl+o`          | Sort albums, on Albums                                                                        |
| `ctrl+r`          | Refresh the source, or reload the stations on Radio                                           |
| `space`           | Play or pause                                                                                 |
| `n`, `p`          | Next or previous track                                                                        |
| `←` `→`           | Seek 5 seconds, or 30 seconds with `shift`. On Artists and the albums grid, they move instead |
| `+` or `=`, `-`   | Volume up or down                                                                             |
| `m`               | Mute                                                                                          |
| `s`, `r`          | Shuffle, and repeat (off, all, one)                                                           |
| `↑` `↓`, `j` `k`  | Move in a list                                                                                |
| `enter`           | Open or play. In the albums list or grid, it opens the album                                  |
| `a`, `A`          | Add to the queue, or add the whole album. In the albums list or grid, both add the album      |
| `v`               | Albums as a list or a grid                                                                    |
| `esc`             | Back                                                                                          |
| `tab` `shift+tab` | Next or previous panel, in the full layout                                                    |
| `q`, `ctrl+c`     | Quit                                                                                          |

`ctrl+c` quits from anywhere. The help overlay, dialogs, the Welcome screen, the remove confirmation and the search boxes take `q` instead of quitting. In the Queue view, `x` removes an entry, `J` and `K` move it down and up, `c` clears everything but the current track, and `S` reshuffles what is up next. The Up next panel takes the same keys while it has focus, and the sidebar takes the list keys and `enter`. On the Sources view, `n` opens the add source menu, and on the Radio view it opens Add station, so on those two views it does not skip. The Radio view also takes `e` to edit a station, `i` to import a playlist and `b` to browse radio-browser.info. With the mouse, a click selects, a double-click plays, the wheel scrolls, and a click on the progress bar seeks. Set `ui.mouse` to `false` to leave the mouse to your terminal.

## Documentation

The full user guide is at **[gofi.nickfedor.com](https://gofi.nickfedor.com/)**: installing, the TUI and every key, each source, playback, settings, themes, remote control, security, and troubleshooting.

- [CLI reference](https://gofi.nickfedor.com/cli-reference/): every command and flag, generated from gofi itself. Its source is in [`docs/content/cli-reference/`](docs/content/cli-reference/_index.md), part of the Hugo site in `docs/`, which you can preview with `hugo server --source docs`.
- [Themes](https://gofi.nickfedor.com/themes/): the built-in themes, the colour tokens and importing.
- [Security](SECURITY.md): what gofi stores, and how to report a vulnerability.
- [Contributing](CONTRIBUTING.md): the development workflow and checks.
- [TUI design](design/README.md): the layout rules and tokens the interface is built to.

## License

gofi is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE.md).
