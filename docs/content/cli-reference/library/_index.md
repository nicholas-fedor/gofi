---
title: "gofi library"
linkTitle: "library"
description: "Scan and search local music"
type: docs
---

Scan and search local music

## Usage

```text
gofi library [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi library scan](/cli-reference/library/scan/) | Index the folders in library.paths, or the OS music folder |
| [gofi library search](/cli-reference/library/search/) | Search the library by title, artist, album and genre |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
