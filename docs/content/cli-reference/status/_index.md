---
title: "gofi status"
linkTitle: "status"
description: "Show what is playing"
type: docs
---

Show what is playing

## Usage

```text
gofi status [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-f`, `--follow` | bool | | Keep printing the state as it changes, waiting for gofi when it is not running |
| `--json` | bool | | Print the state as JSON |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
