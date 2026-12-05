---
title: "gofi podcast episodes"
linkTitle: "episodes"
description: "List a podcast's episodes, newest first"
type: docs
---

List a podcast's episodes, newest first

List a podcast's episodes, newest first, with their numbers, which podcast play takes.

## Usage

```text
gofi podcast episodes NAME... [flags]
```

## Examples

```bash
gofi podcast episodes "Song Exploder" --limit 5
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-n`, `--limit` | int | `20` | Most episodes to list, newest first, or 0 for every episode |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
