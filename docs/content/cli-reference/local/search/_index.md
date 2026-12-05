---
title: "gofi local search"
linkTitle: "search"
description: "Search the local files by title, artist, album and genre"
type: docs
---

Search the local files by title, artist, album and genre

## Usage

```text
gofi local search QUERY... [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
