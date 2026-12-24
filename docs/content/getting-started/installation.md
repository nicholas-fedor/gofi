---
title: Installation
description: Install gofi and its optional dependencies on Linux, macOS, or Windows
weight: 1
---

## Linux Packages

Download the package for your distribution from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest) and install it.

{{< tabs >}}
{{< tab name="Debian, Ubuntu" >}}

```bash
sudo dpkg -i gofi_linux_*.deb
```

{{< /tab >}}
{{< tab name="Fedora, RHEL, openSUSE" >}}

```bash
sudo rpm -Uvh gofi_linux_*.rpm
```

{{< /tab >}}
{{< tab name="Alpine" >}}

```bash
sudo apk add --allow-untrusted gofi_linux_*.apk
```

{{< /tab >}}
{{< tab name="Arch, Manjaro" >}}

```bash
sudo pacman -U gofi_linux_*.pkg.tar.zst
```

{{< /tab >}}
{{< /tabs >}}

The package also installs:

- An entry in your app launcher
- The systemd unit of the [background service](../../usage/service/)

The Alpine package does not include the systemd unit.

## Release Archives

Download the archive for your system from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest). Extract it and put the `gofi` binary on your `PATH`.

| System  | Architecture            | Archive                                 |
|---------|-------------------------|-----------------------------------------|
| Linux   | amd64                   | `gofi_linux_amd64_<version>.tar.gz`     |
| Linux   | arm64                   | `gofi_linux_arm64v8_<version>.tar.gz`   |
| macOS   | Intel and Apple silicon | `gofi_macOS_universal_<version>.tar.gz` |
| Windows | amd64                   | `gofi_windows_amd64_<version>.zip`      |
| Windows | arm64                   | `gofi_windows_arm64v8_<version>.zip`    |

The Linux archives include the desktop files and the systemd service under `lib/` and `share/`. Copy them into `/usr` if you want them. They expect the binary at `/usr/bin/gofi`.

The Linux binary needs glibc. On Alpine, use the package or install `gcompat` first.

### Unsigned Binaries

The macOS and Windows binaries are unsigned. Your system may block one you downloaded with a browser.

[Verify the download](#verify-a-download) before you unblock it.

{{< tabs >}}
{{< tab name="macOS" >}}

```bash
xattr -d com.apple.quarantine gofi
```

{{< /tab >}}
{{< tab name="Windows" >}}

```powershell
Unblock-File gofi.exe
```

{{< /tab >}}
{{< /tabs >}}

## Go

```bash
go install github.com/nicholas-fedor/gofi@latest
```

This installs the binary alone.

## From Source

You need Go and [Task](https://taskfile.dev).

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task install
```

On Linux, this also installs the desktop files, the systemd user service, and the Plasma widget where your system supports them.

## Optional Dependencies

gofi plays MP3, FLAC, Ogg Vorbis, and WAV without any of these.

| Dependency                                                          | Needed for                                                                                                              |
|---------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------|
| [ffmpeg](https://ffmpeg.org)                                        | [Other formats](../../usage/audio/#formats) like AAC and Opus. YouTube, SoundCloud, and some radio stations also need it |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) and a JavaScript runtime | [YouTube live streams and browser cookies](../../usage/sources/youtube/#yt-dlp)                                         |
| A keyring. macOS, Windows, and most Linux desktops have one          | Storing credentials. Without one, gofi can use an [encrypted file](../../usage/credentials/#encrypted-file)             |

On Linux, gofi plays through PipeWire or PulseAudio. It uses ALSA when neither runs.

Run `gofi doctor` to check what gofi finds on your system. [Troubleshooting](../../troubleshooting/#gofi-doctor) explains the results.

## Shell Completion

gofi has completion scripts for [bash](../../usage/cli-reference/completion/bash/), [zsh](../../usage/cli-reference/completion/zsh/), [fish](../../usage/cli-reference/completion/fish/), and [PowerShell](../../usage/cli-reference/completion/powershell/).

## Verify a Download

Check the signature of `checksums.txt` with [cosign](https://docs.sigstore.dev/cosign/). Then check the checksum of your download.

```bash
cosign verify-blob \
  --bundle checksums.txt.sig \
  --certificate-identity-regexp '^https://github.com/nicholas-fedor/gofi/' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

On macOS, use `shasum -a 256` in place of `sha256sum`. On Windows, compare the output of `Get-FileHash` with the line in `checksums.txt`.

You can also check the build provenance with the GitHub CLI.

```bash
gh attestation verify gofi_linux_amd64_<version>.tar.gz --repo nicholas-fedor/gofi
```

Each archive also has an SPDX software bill of materials named `<archive>.sbom.json`.

## Plasma Widget

The widget shows the current track in your KDE Plasma panel or on your desktop. It is a separate package named `gofi-plasma-widget`.

Requirements:

- KDE Plasma 6.4 or later
- The `gofi` package from [Linux Packages](#linux-packages)

Download the widget package for your distribution from the [latest release](https://github.com/nicholas-fedor/gofi/releases/latest) and install it. The same file works on amd64 and arm64.

{{< tabs >}}
{{< tab name="Debian, Ubuntu" >}}

```bash
sudo dpkg -i gofi-plasma-widget_linux_all_*.deb
```

{{< /tab >}}
{{< tab name="Fedora, RHEL, openSUSE" >}}

```bash
sudo rpm -Uvh gofi-plasma-widget_linux_all_*.rpm
```

{{< /tab >}}
{{< tab name="Alpine" >}}

```bash
sudo apk add --allow-untrusted gofi-plasma-widget_linux_all_*.apk
```

{{< /tab >}}
{{< tab name="Arch, Manjaro" >}}

```bash
sudo pacman -U gofi-plasma-widget_linux_all_*.pkg.tar.zst
```

{{< /tab >}}
{{< /tabs >}}

Then add it to your panel or desktop:

1. Right-click the panel or the desktop.
2. Choose **Add or Manage Widgets…**.
3. Search for **gofi** and drag it into place.

After you upgrade the package, restart the Plasma shell to load the new version.

```bash
systemctl --user restart plasma-plasmashell.service
```

## Uninstall

Run `gofi quit` first. If you use the systemd service, turn it off too.

```bash
systemctl --user disable --now gofi
```

Then remove gofi the way you installed it.

| Installed with  | Remove with                                                 |
|-----------------|-------------------------------------------------------------|
| Debian, Ubuntu  | `sudo apt remove gofi`                                      |
| Fedora, RHEL    | `sudo dnf remove gofi`                                      |
| openSUSE        | `sudo zypper remove gofi`                                   |
| Alpine          | `sudo apk del gofi`                                         |
| Arch, Manjaro   | `sudo pacman -R gofi`                                       |
| Release archive | Delete the files you copied                                 |
| Go              | Delete `gofi` from `$GOBIN` or from `bin` in your `$GOPATH` |
| Source          | `task uninstall`                                            |

If you installed the Plasma widget package, add `gofi-plasma-widget` to the command.

Your settings and library stay. [Starting Over](../../usage/files/#starting-over) covers how to delete them.
