---
title: "gofi doctor"
linkTitle: "doctor"
description: "Check that gofi can run on this system"
type: docs
---

Check that gofi can run on this system

Check what gofi needs on this system. It checks the audio output at the audio.sample_rate setting and ffmpeg for the formats gofi has no decoder of its own for. It checks the session bus for media controls and notifications. Unless secrets.backend is file, it checks the OS keyring (Secret Service, the macOS Keychain or Windows Credential Manager). While gofi runs, the audio output and ffmpeg are the ones it plays with, and doctor opens no second audio device. The keyring check reads only an item gofi never writes, so it reads no credential and writes nothing. A locked keyring may ask to be unlocked, as it does when gofi starts. For YouTube, it reports yt-dlp, its yt-dlp-ejs scripts and the JavaScript runtimes yt-dlp can use, as warnings only.

## Usage

```text
gofi doctor [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
