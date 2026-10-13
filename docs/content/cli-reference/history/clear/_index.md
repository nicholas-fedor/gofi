---
title: "gofi history clear"
linkTitle: "clear"
description: "Delete every play from the history"
type: docs
---

Delete every play from the history

Delete every play from the history, after asking on the terminal. --yes clears without asking, and without a terminal to ask on, clear needs it.

## Usage

```text
gofi history clear [flags]
```

## Examples

```bash
gofi history clear
gofi history clear --yes
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-y`, `--yes` | bool | | Clear without asking |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
