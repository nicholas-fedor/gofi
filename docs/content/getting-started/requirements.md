---
title: Requirements
description: What gofi needs to play audio, the optional ffmpeg and keyring, and the terminal
weight: 2
---

gofi runs on Linux, macOS and Windows, on amd64 and arm64. It needs an audio output, and works better with a few optional pieces.

## Audio

| System  | Needs                                                                                                                   |
|---------|-------------------------------------------------------------------------------------------------------------------------|
| Linux   | PulseAudio, or PipeWire through its PulseAudio server (`pipewire-pulse`). Without either, ALSA through `libasound.so.2` |
| macOS   | Nothing extra                                                                                                           |
| Windows | Nothing extra                                                                                                           |

gofi is built without cgo, so it has no audio libraries to link at build time. On Linux it talks to the PulseAudio server itself, and loads `libasound.so.2` only when it falls back to ALSA. [Audio output](../../usage/playback/output/) covers the details.

## ffmpeg (Optional)

gofi decodes MP3, MP2, FLAC, Ogg Vorbis and WAV itself. [ffmpeg](https://ffmpeg.org) adds AAC, M4A and ALAC, Opus, WebM, WMA, AIFF, Monkey's Audio and WavPack files, the radio stations, server streams and podcast episodes in AAC, MP4, Opus or WebM, and HLS stations that send AAC or MPEG-TS. [YouTube](../../sources/youtube/) and [SoundCloud](../../sources/soundcloud/) need it too. Install it with your system's package manager. gofi looks for `ffmpeg` on your `PATH` when it starts.

## yt-dlp (Optional)

The [YouTube source](../../sources/youtube/) plays YouTube and YouTube Music through [yt-dlp](https://github.com/yt-dlp/yt-dlp), which you install, with a JavaScript runtime such as Deno. gofi never downloads either for you. [What it needs](../../sources/youtube/#what-it-needs) lists the details.

## A Keyring (Optional)

gofi keeps the credentials of your servers and scrobbling services in the OS keyring:

- **Linux**: the Secret Service, from gnome-keyring, KWallet or KeePassXC.
- **macOS**: the Keychain.
- **Windows**: the Credential Manager.

Without one, as on a server or in a minimal desktop session, gofi can keep them in a passphrase-protected file instead. Local files and radio need no credentials at all. See [Security and privacy](../../reference/security/#without-a-keyring).

## A Desktop Session (Optional)

On Linux, a D-Bus session bus gives gofi [media controls and notifications](../../usage/desktop/). Every desktop has one. Without it, gofi plays as usual.

## The Terminal

- At least 30×5 for the mini player, 80×24 for the compact layout, and 120×28 for the full layout. See [Layouts](../../usage/tui/#layouts).
- 256 colours or truecolor for cover art, and kitty graphics or sixel to draw it at the terminal's own resolution. With 16 colours, gofi draws everything but the covers. See [Cover art](../../usage/tui/#cover-art).
- A font with the box-drawing and block characters, which every common terminal font has. gofi needs no Nerd Font or emoji.
- Mouse reporting, for the [mouse](../../usage/tui/mouse/). Turn it off with `gofi config set ui.mouse false` to keep the terminal's own selection.

## Check Your System

```bash
gofi doctor
```

`gofi doctor` opens the audio output, looks for ffmpeg, checks the desktop session and the keyring, and looks for yt-dlp and what it needs to play YouTube:

```console
$ gofi doctor
ok    audio output  PipeWire, each track at its own rate, stereo, float32
ok    ffmpeg        /usr/bin/ffmpeg, resamples with soxr
warn  desktop       no session bus, so no media controls or notifications
ok    keyring       Secret Service on the session bus
ok    yt-dlp        /usr/bin/yt-dlp 2026.08.19
ok    yt-dlp-ejs    0.8.0
ok    js runtime    deno 2.9.7, also node 24.21.0, bun 1.4.2 (newer than 1.3.14)
```

[Troubleshooting](../../reference/troubleshooting/#gofi-doctor) explains each line.
