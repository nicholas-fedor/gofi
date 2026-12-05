---
title: "gofi source add"
linkTitle: "add"
description: "Add a music server, YouTube or SoundCloud"
type: docs
---

Add a music server, YouTube or SoundCloud

## Usage

```text
gofi source add [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi source add jellyfin](/cli-reference/source/add/jellyfin/) | Add a Jellyfin server, with a password or a Quick Connect code |
| [gofi source add plex](/cli-reference/source/add/plex/) | Add a Plex Media Server, approving gofi on plex.tv |
| [gofi source add soundcloud](/cli-reference/source/add/soundcloud/) | Add your SoundCloud account, through your own SoundCloud app |
| [gofi source add subsonic](/cli-reference/source/add/subsonic/) | Add a Navidrome or other Subsonic-compatible server |
| [gofi source add youtube](/cli-reference/source/add/youtube/) | Turn on YouTube and YouTube Music, played through the yt-dlp you install |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
