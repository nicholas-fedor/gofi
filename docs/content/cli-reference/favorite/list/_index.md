---
title: "gofi favorite list"
linkTitle: "list"
description: "List the favorites, newest first"
type: docs
---

List the favorites, newest first

List the favorites, newest first, with their kind, or only those of one kind with --kind, and why one cannot play when it cannot: source removed, or missing.

## Usage

```text
gofi favorite list [flags]
```

## Examples

```bash
gofi favorite list
gofi favorite list --kind album
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-k`, `--kind` | string | | List only one kind: track, album, artist or station |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
