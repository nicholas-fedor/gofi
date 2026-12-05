---
title: "gofi source add youtube"
linkTitle: "youtube"
description: "Turn on YouTube and YouTube Music, played through the yt-dlp you install"
type: docs
---

Turn on YouTube and YouTube Music, played through the yt-dlp you install

Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a JavaScript runtime such as Deno. gofi doctor checks both. The source is called YouTube unless you name it, and shows in gofi from its next start. gofi source remove YouTube turns it off.

With no flag, gofi reads YouTube as an anonymous viewer and keeps no credentials. --cookies-from-browser has yt-dlp read your YouTube session from a browser for your playlists, searches and playback, and gofi keeps only the browser and profile names. --google lists your playlists through the YouTube Data API with your own Google Cloud OAuth client of the TVs and Limited Input devices type. gofi asks for its client ID and secret on the terminal and shows a code to enter at google.com/device. It keeps the client and the refresh token in the secrets store. Search and playback stay anonymous with a Google account alone. With both, your playlists list through the API. Watch later, History, search and playback then read the browser's session.

## Usage

```text
gofi source add youtube [NAME] [flags]
```

## Examples

```bash
gofi source add youtube
gofi source add youtube --cookies-from-browser firefox
gofi source add youtube --google
gofi source add youtube --cookies-from-browser brave --google
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--cookies-from-browser` | string | | Have yt-dlp read your YouTube session from a browser, as BROWSER[:PROFILE], such as firefox or chrome:"Profile 1" |
| `--google` | bool | | List your playlists through a Google account, with your own OAuth client of the TVs and Limited Input devices type, whose ID and secret are asked for. With --cookies-from-browser, Watch later, History, search and playback read the browser's session |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
