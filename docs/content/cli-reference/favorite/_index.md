---
title: "gofi favorite"
linkTitle: "favorite"
description: "Mark tracks, albums, artists and stations as favorites"
type: docs
---

Mark tracks, albums, artists and stations as favorites

Keep favorites of your own in gofi: tracks and podcast episodes, albums and artists from any source, and your radio stations. A favorite whose source is gone, such as a removed server, a moved file or a removed station, stays and is shown as unavailable.

## Usage

```text
gofi favorite [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi favorite add](/cli-reference/favorite/add/) | Mark the track playing, its album or artist, or a station as a favorite |
| [gofi favorite list](/cli-reference/favorite/list/) | List the favorites, newest first |
| [gofi favorite remove](/cli-reference/favorite/remove/) | Unmark the track playing, its album or artist, or a station |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
