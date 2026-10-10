---
title: Install
description: Install gofi from a release archive, a Linux package, go install or the source
weight: 1
---

gofi is one binary, built without cgo, for Linux, macOS and Windows on amd64 and arm64. Pick whichever way of installing suits your system, then check the [requirements](/getting-started/requirements/).

## Release archives

Download the archive for your system from the [releases page](https://github.com/nicholas-fedor/gofi/releases/latest), extract it, and put `gofi` (or `gofi.exe` on Windows) on your `PATH`.

| System  | Archive                                 |
|---------|-----------------------------------------|
| Linux   | `gofi_linux_amd64_<version>.tar.gz`     |
| Linux   | `gofi_linux_arm64v8_<version>.tar.gz`   |
| macOS   | `gofi_macOS_universal_<version>.tar.gz` |
| Windows | `gofi_windows_amd64_<version>.zip`      |
| Windows | `gofi_windows_arm64v8_<version>.zip`    |

The macOS archive holds one universal binary that runs on both Intel and Apple silicon. Every archive also carries the license and the README.

## Linux packages

Each release attaches `.deb`, `.rpm`, `.apk` and Arch Linux packages for amd64 and arm64, named like the archives, such as `gofi_linux_amd64_<version>.deb`. Download the one for your distribution, then install it from the directory you saved it in. The package installs `gofi` to `/usr/bin`.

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

The `.deb` and `.rpm` packages suggest ffmpeg, which gofi uses for the formats it does not decode itself. Install it alongside if you want those. See [ffmpeg](/getting-started/requirements/#ffmpeg-optional).

## Verify a download

Each release's `checksums.txt` is signed with Sigstore keyless signing, and every file it lists has a build provenance attestation. Check the signature of `checksums.txt` with [cosign](https://docs.sigstore.dev/cosign/), then the checksum of your download:

```bash
cosign verify-blob \
  --bundle checksums.txt.sig \
  --certificate-identity-regexp '^https://github.com/nicholas-fedor/gofi/' \
  --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

Or check the provenance of a file with the GitHub CLI:

```bash
gh attestation verify gofi_linux_amd64_<version>.tar.gz --repo nicholas-fedor/gofi
```

Each archive also has an SPDX software bill of materials, `<archive>.sbom.json`.

## With Go

With Go 1.27.1 or later:

```bash
go install github.com/nicholas-fedor/gofi@latest
```

This puts `gofi` in `$GOBIN`, or in `$(go env GOPATH)/bin` when `GOBIN` is not set.

## From source

With Go 1.27.1 or later and [Task](https://taskfile.dev):

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task install
```

`task install` builds gofi without cgo, with its version stamped in, and installs it to `$GOBIN`. `task build` builds `./bin/gofi` instead, and `task uninstall` removes an installed copy. [CONTRIBUTING.md](https://github.com/nicholas-fedor/gofi/blob/main/CONTRIBUTING.md) covers the rest of the development setup.

## Shell completion

`gofi completion` writes a completion script for bash, zsh, fish or PowerShell. For bash, in the current shell:

```bash
source <(gofi completion bash)
```

The [completion reference](/cli-reference/completion/) shows how to load it in every new session for each shell.

## Check the install

```bash
gofi version
gofi doctor
```

`gofi doctor` checks the audio output, ffmpeg, the desktop integration and the keyring, and [Troubleshooting](/troubleshooting/#gofi-doctor) explains each line. Then [start gofi](/getting-started/first-run/).
