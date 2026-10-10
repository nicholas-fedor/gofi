---
title: "gofi scrobble lastfm"
linkTitle: "lastfm"
description: "Link Last.fm"
type: docs
---

Link Last.fm

## Usage

```text
gofi scrobble lastfm [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi scrobble lastfm login](/cli-reference/scrobble/lastfm/login/) | Link Last.fm with your own API account from last.fm/api/account/create |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
