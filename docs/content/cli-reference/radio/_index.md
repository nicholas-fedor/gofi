---
title: "gofi radio"
linkTitle: "radio"
description: "Add, list, import, play and remove internet radio stations"
type: docs
---

Add, list, import, play and remove internet radio stations

## Usage

```text
gofi radio [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi radio add](/cli-reference/radio/add/) | Add a station by its stream URL |
| [gofi radio import](/cli-reference/radio/import/) | Add every station of an M3U or PLS playlist |
| [gofi radio list](/cli-reference/radio/list/) | List the stations |
| [gofi radio play](/cli-reference/radio/play/) | Play a station in the running gofi |
| [gofi radio remove](/cli-reference/radio/remove/) | Remove a station |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
