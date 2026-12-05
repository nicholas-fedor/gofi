---
title: "gofi local"
linkTitle: "local"
description: "Scan and search local music"
type: docs
---

Scan and search local music

## Usage

```text
gofi local [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi local scan](/cli-reference/local/scan/) | Index the folders in local.paths, or the OS music folder |
| [gofi local search](/cli-reference/local/search/) | Search the local files by title, artist, album and genre |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
