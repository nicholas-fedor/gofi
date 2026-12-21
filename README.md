<!-- markdownlint-disable -->

<p align="center">
  <img src=".github/assets/logo.svg" alt="gofi logo" width="128"/>
</p>

<h1 align="center">gofi</h1>

<p align="center">
  <em>A terminal music player.</em>
</p>

<!-- markdownlint-enable -->

gofi plays your local music, your Navidrome, Jellyfin and Plex servers, internet radio, podcasts, YouTube, YouTube Music and SoundCloud from one terminal window. Local files are indexed into a small database. gofi keeps a copy of each server's album and track lists there too, so they scroll as fast as your own files. Streaming services are browsed live, and a search asks every source at once.

**Documentation: [gofi.nickfedor.com](https://gofi.nickfedor.com/)**

## Contents

- [Features](#features)
- [Requirements](#requirements)
- [Install](#install)
  - [Release Archives](#release-archives)
  - [Linux Packages](#linux-packages)
  - [Verify a Download](#verify-a-download)
  - [Go](#go)
  - [From Source](#from-source)
- [Quick Start](#quick-start)
  - [The First Run](#the-first-run)
  - [Adding Sources](#adding-sources)
  - [Remote Control](#remote-control)
  - [Settings](#settings)
- [Documentation](#documentation)
- [License](#license)

## Features

- **Local files**, indexed from your music folders and watched for changes. MP3, MP2 (`.mp2` and `.mpa`), FLAC, Ogg Vorbis (`.ogg` and `.oga`) and WAV play natively. AAC and ALAC (`.m4a`, `.m4b`, `.mp4` and `.aac`), Opus, WebM, Matroska audio (`.mka`), WMA, AIFF, APE and WavPack play through ffmpeg when it is installed.
- **Navidrome and other Subsonic servers, Jellyfin and Plex**, with their album and track lists copied to your computer, so they scroll without waiting on the server. The music stays on the server.
- **Internet radio** from Icecast, Shoutcast and HLS stations, with the title the station sends. Find stations on radio-browser.info, or import M3U and PLS playlists.
- **Podcasts** from their RSS or Atom feeds. Each episode resumes where it stopped, and OPML lists import and export. A private feed's URL, such as a Patreon or Substack one, lives in the secrets store.
- **YouTube and YouTube Music** through the yt-dlp you install. gofi reads YouTube as an anonymous viewer, or lists your playlists through your browser's cookies or a Google account.
- **SoundCloud** through its official API, with your likes, reposts and playlists. It signs in with an app you register with SoundCloud.
- **Parallel search** across every source, with the results grouped by source. Any source can sit out of search.
- **Playlists of your own** that mix tracks and podcast episodes from any source, **favorites**, and a **history** of what you played.
- **Cover art** from tags, folder images, servers and stations. gofi draws it with kitty graphics or sixel at the terminal's own resolution, or as half blocks where the terminal has neither.
- **Remote control** from the shell with `gofi play`, `gofi status` and friends.
- **A background service**, `gofi serve`, which keeps playing without the TUI. On Linux and macOS, `gofi` in any terminal opens the TUI on it.
- **Desktop integration** on Linux: MPRIS media controls, notifications, a tray icon, a KDE Plasma widget and a systemd user service.
- **Scrobbling** to ListenBrainz, Last.fm (with your own API account) and the music servers, with an offline queue.
- **ReplayGain** by track, by album, or by album while the neighbouring tracks in play order are from the same album.
- **A sleep timer** that pauses after a while or at the end of the track.
- **25 built-in themes**, including a Terminal (ANSI) theme that uses your terminal's own colours. Import Ghostty, base16, base24 and gofi themes.
- **Credentials only in the OS keyring**, or in an encrypted file you choose. gofi never stores a password.
- **Layouts** for every terminal size, from a mini player at 30×5 to a full layout with an Up next panel at 180 columns, with mouse support.
- **One binary**, built without cgo, for Linux, macOS and Windows on amd64 and arm64.

## Requirements

- **Audio on Linux:** PulseAudio, or PipeWire through its PulseAudio server (`pipewire-pulse`). Without either, gofi uses ALSA through `libasound.so.2`. macOS and Windows need nothing extra.
- **ffmpeg (optional):** for the formats listed above that gofi does not decode itself, for streams and episodes in AAC, MP4, Opus or WebM, and for YouTube and SoundCloud.
- **yt-dlp (optional):** for YouTube, with a JavaScript runtime such as Deno.
- **A keyring (optional):** the Secret Service (gnome-keyring, KWallet or KeePassXC) on Linux, the Keychain on macOS, or the Credential Manager on Windows. Without one, gofi can keep credentials in a passphrase-protected file instead.
- **A terminal with 256 colours or truecolor** to see cover art. Kitty graphics or sixel draw it sharp, in terminals such as kitty, Ghostty, Konsole, WezTerm, or VS Code with `terminal.integrated.enableImages` on.

`gofi doctor` checks the audio output, ffmpeg, the desktop integration, the keyring and yt-dlp:

```bash
gofi doctor
```

## Install

### Release Archives

Download the archive for your system from the [releases page](https://github.com/nicholas-fedor/gofi/releases/latest), extract it, and put `gofi` (or `gofi.exe`) on your `PATH`.

| System  | Archive                                 |
|---------|-----------------------------------------|
| Linux   | `gofi_linux_amd64_<version>.tar.gz`     |
| Linux   | `gofi_linux_arm64v8_<version>.tar.gz`   |
| macOS   | `gofi_macOS_universal_<version>.tar.gz` |
| Windows | `gofi_windows_amd64_<version>.zip`      |
| Windows | `gofi_windows_arm64v8_<version>.zip`    |

The macOS archive contains one universal binary for Intel and Apple silicon. The Linux archives also contain, under `lib/` and `share/`, the systemd user service, the D-Bus activation file, the app entry, the icons and the KDE Plasma widget, laid out as under `/usr`.

### Linux Packages

Releases attach `.deb`, `.rpm`, `.apk` and Arch packages for amd64 and arm64. Download the one for your distribution, then install it from the directory you saved it in. Besides the binary, each package installs the app entry, the icon and the D-Bus activation file. Every package but Alpine's also installs the systemd user service.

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

### Verify a Download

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

With the Go version [`go.mod`](go.mod) names, or later:

```bash
go install github.com/nicholas-fedor/gofi@latest
```

This installs the binary alone, without the background service, the app entry, the icon or the Plasma widget.

### From Source

With the Go version `go.mod` names, or later, and [Task](https://taskfile.dev):

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task install
```

On Linux, `task install` also installs the app entry, the icon and the D-Bus activation file for your user. It adds the systemd user service when systemd runs your session, and the Plasma widget when KDE Plasma 6 is installed. `task build` builds `./bin/gofi` instead.

## Quick Start

### The First Run

Start gofi:

```bash
gofi
```

The first run opens the **Welcome** screen. It offers your music folder (add more with **+ add folder**), the servers to add (**+ Jellyfin**, **+ Navidrome**, **+ Plex** and **+ Radio**) and a theme. **Start** saves the folders and the theme, scans the folders and opens the library. **Skip** puts back the theme you started with and goes straight to the library.

Then press:

- `1` to `7` for Artists, Albums, Tracks, Playlists, Queue, Radio and Sources.
- `/` to search every source.
- `enter` to play, and `space` to pause.
- `?` for the main keys.

[Keys](https://gofi.nickfedor.com/latest/usage/tui/keys/) lists every key, and [Mouse](https://gofi.nickfedor.com/latest/usage/tui/mouse/) what each click does.

### Adding Sources

In the TUI, `n` in the Sources view (`7`) opens the add source menu for Jellyfin, Navidrome and other Subsonic servers, Plex, SoundCloud and YouTube. The Radio view (`6`) adds, imports and browses for stations.

From the shell, add sources while gofi is closed, since their credentials never cross gofi's socket. Stations, podcasts and music folders can be added whether gofi runs or not:

```bash
gofi source add subsonic home https://music.example.com --user you
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
gofi source add plex den
gofi source add youtube --cookies-from-browser firefox
gofi source add soundcloud
gofi radio search groove salad
gofi radio add --from-browser 960e57c5
gofi podcast add https://feeds.example.com/song-exploder.xml
gofi config set local.paths ~/Music /mnt/music
```

[Sources](https://gofi.nickfedor.com/latest/sources/) covers each kind, how it signs in and what it plays.

### Remote Control

While gofi runs, these commands control it from another terminal:

| Command                                               | Does                                                                           |
|-------------------------------------------------------|--------------------------------------------------------------------------------|
| `gofi play [PATH...\|LINK...]`                        | Plays files, folders or YouTube links in place of the queue, or resumes        |
| `gofi pause`, `gofi resume`, `gofi toggle`            | Pauses or resumes playback                                                     |
| `gofi next`, `gofi prev`                              | Skips forward or back                                                          |
| `gofi seek 1:30`, `gofi seek +10s`                    | Seeks to a position or by an offset                                            |
| `gofi volume 70`, `gofi volume +5`                    | Sets or changes the volume in percent                                          |
| `gofi repeat off\|all\|one`, `gofi shuffle [on\|off]` | Sets the repeat and shuffle modes                                              |
| `gofi status [--json] [--follow]`                     | Shows what is playing, once or as it changes                                   |
| `gofi queue`                                          | Lists the queue, with `add`, `remove`, `jump`, `move`, `clear` and `reshuffle` |
| `gofi sleep 30m`                                      | Pauses playback in 30 minutes                                                  |

On Linux, gofi is also an MPRIS player named `gofi`, so desktop media controls and `playerctl -p gofi` work. [Remote Control](https://gofi.nickfedor.com/latest/usage/remote-control/) lists every command, and which ones need gofi closed.

### Settings

Settings live in gofi's database, not in a file. Change them in the TUI's Settings (`,`), or with `gofi config` whether gofi runs or not:

```bash
gofi config list
gofi config set audio.replaygain album
gofi config reset audio.replaygain
gofi config export settings.toml
```

[Settings](https://gofi.nickfedor.com/latest/usage/settings/) lists every setting with its default. [Files and Paths](https://gofi.nickfedor.com/latest/reference/files/) shows where gofi keeps its database, cache and log.

## Documentation

The full user guide is at **[gofi.nickfedor.com](https://gofi.nickfedor.com/)**:

- [Getting Started](https://gofi.nickfedor.com/latest/getting-started/): installing, the requirements and the first run.
- [The TUI](https://gofi.nickfedor.com/latest/usage/tui/): the layouts, the views, every key and the mouse.
- [Sources](https://gofi.nickfedor.com/latest/sources/): each source, and search.
- [Playback](https://gofi.nickfedor.com/latest/usage/playback/): the queue, playlists, favorites, history, seeking, ReplayGain and the sleep timer.
- [Desktop Integration](https://gofi.nickfedor.com/latest/usage/desktop/): the background service, the tray icon, the Plasma widget, media controls and notifications.
- [Scrobbling](https://gofi.nickfedor.com/latest/usage/scrobbling/), [Themes](https://gofi.nickfedor.com/latest/usage/themes/) and [Troubleshooting](https://gofi.nickfedor.com/latest/reference/troubleshooting/).
- [CLI Reference](https://gofi.nickfedor.com/latest/reference/cli-reference/): every command and flag, generated from gofi itself. Its source is in [`docs/content/reference/cli-reference/`](docs/content/reference/cli-reference/_index.md), part of the Hugo site in `docs/`, which you can preview with `task docs`.

In this repository:

- [Security](SECURITY.md): what gofi stores, and how to report a vulnerability.
- [Contributing](CONTRIBUTING.md): the development workflow and checks.
- [TUI Design](design/README.md): the layout rules and tokens the interface is built to.

## License

gofi is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE.md).
