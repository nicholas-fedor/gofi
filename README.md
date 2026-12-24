<!-- markdownlint-disable MD033 MD041 -->
<div align="center">

<img src=".github/assets/logo.svg" alt="" width="128">

# gofi

A terminal music player.

[![Latest Version](https://img.shields.io/github/v/release/nicholas-fedor/gofi)](https://github.com/nicholas-fedor/gofi/releases/latest)
[![Coverage](https://codecov.io/gh/nicholas-fedor/gofi/branch/main/graph/badge.svg)](https://codecov.io/gh/nicholas-fedor/gofi)
[![Go Version](https://img.shields.io/github/go-mod/go-version/nicholas-fedor/gofi)](go.mod)
[![Documentation](https://img.shields.io/badge/Docs-gofi.nickfedor.com-0E7490.svg)](https://gofi.nickfedor.com/)
[![License: AGPL-3.0-or-later](https://img.shields.io/badge/License-AGPL--3.0--or--later-blue.svg)](LICENSE.md)

</div>
<!-- markdownlint-restore -->

gofi plays music from your files, media servers, and streaming services in one terminal window. See the [documentation](https://gofi.nickfedor.com/) for more information.

![gofi showing a grid of album covers, a search across sources, and a track playing](.github/assets/demo.webp)

## Features

- Search your files, servers, and streaming services at once.
- Build playlists that mix tracks from different sources.
- Run it as a background service and close the terminal without stopping the music.
- Control playback from the shell or a script.
- Use media keys, desktop notifications, a tray icon, and a KDE Plasma widget on Linux.
- Scrobble to ListenBrainz and Last.fm.
- Keep your sign-ins in the system keyring or an encrypted file.

## Installation

### Linux Packages

Download the package for your distribution from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest) and install it.

| Distribution           | Command                                           |
|------------------------|---------------------------------------------------|
| Debian, Ubuntu         | `sudo dpkg -i gofi_linux_*.deb`                   |
| Fedora, RHEL, openSUSE | `sudo rpm -Uvh gofi_linux_*.rpm`                  |
| Alpine                 | `sudo apk add --allow-untrusted gofi_linux_*.apk` |
| Arch, Manjaro          | `sudo pacman -U gofi_linux_*.pkg.tar.zst`         |

### Binaries

Download the archive for your system from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest). Extract it and put `gofi` on your `PATH`.

| System  | Architecture            | Archive                                 |
|---------|-------------------------|-----------------------------------------|
| Linux   | amd64                   | `gofi_linux_amd64_<version>.tar.gz`     |
| Linux   | arm64                   | `gofi_linux_arm64v8_<version>.tar.gz`   |
| macOS   | Intel and Apple silicon | `gofi_macOS_universal_<version>.tar.gz` |
| Windows | amd64                   | `gofi_windows_amd64_<version>.zip`      |
| Windows | arm64                   | `gofi_windows_arm64v8_<version>.zip`    |

You can [verify a download](https://gofi.nickfedor.com/latest/getting-started/installation/#verify-a-download) with cosign or the GitHub CLI.

### Go

```bash
go install github.com/nicholas-fedor/gofi@latest
```

### From Source

You need Go and [Task](https://taskfile.dev).

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task install
```

### Optional Dependencies

gofi plays MP3, FLAC, Ogg Vorbis, and WAV files without any of these.

| Dependency                                                          | Needed for                                              |
|---------------------------------------------------------------------|---------------------------------------------------------|
| [ffmpeg](https://ffmpeg.org)                                        | AAC, ALAC, Opus, YouTube, SoundCloud, and some stations |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) and a JavaScript runtime | YouTube live streams and browser cookies                |

Run `gofi doctor` to check what gofi finds on your system.

## Usage

Start gofi from the terminal to launch the TUI:

```bash
gofi
```

If the daemon is already started, then this will connect to the running daemon.

## Plasma Widget

The widget shows the current track and playback controls in your KDE Plasma panel or on your desktop. It needs KDE Plasma 6.4 or later and the `gofi` package.

Download the widget package from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest) and install it.

| Distribution           | Command                                                             |
|------------------------|---------------------------------------------------------------------|
| Debian, Ubuntu         | `sudo dpkg -i gofi-plasma-widget_linux_all_*.deb`                   |
| Fedora, RHEL, openSUSE | `sudo rpm -Uvh gofi-plasma-widget_linux_all_*.rpm`                  |
| Alpine                 | `sudo apk add --allow-untrusted gofi-plasma-widget_linux_all_*.apk` |
| Arch, Manjaro          | `sudo pacman -U gofi-plasma-widget_linux_all_*.pkg.tar.zst`         |

Then add it to your panel or desktop:

1. Right-click the panel or the desktop.
2. Choose **Add or Manage Widgets…**.
3. Search for **gofi** and drag it into place.

## Contributing

See the [contributing guide](CONTRIBUTING.md).

## License

gofi is licensed under the [GNU Affero General Public License v3.0 or later](LICENSE.md).
