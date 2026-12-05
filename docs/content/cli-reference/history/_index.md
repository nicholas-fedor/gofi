---
title: "gofi history"
linkTitle: "history"
description: "List what you played recently, newest first"
type: docs
---

List what you played recently, newest first

List what you played recently, newest first, with when each play started. A track, a podcast episode or a station counts as played once each time it starts, after you heard 30 seconds of it. A shorter one counts once you heard it to its end. A station's play shows the title its stream named then. gofi keeps the newest 10000 plays.

## Usage

```text
gofi history [flags]
gofi history [command]
```

## Examples

```bash
gofi history
gofi history --limit 10
```

## Commands

| Command | Description |
| --- | --- |
| [gofi history clear](/cli-reference/history/clear/) | Delete every play from the history |

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-n`, `--limit` | int | `50` | Most plays to list, newest first, or 0 for every play |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
