---
title: "gofi auth init"
linkTitle: "init"
description: "Choose the OS keyring or an encrypted file for credentials"
type: docs
---

Choose the OS keyring or an encrypted file for credentials

## Usage

```text
gofi auth init [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--backend` | string | `keyring` | Where credentials are stored: keyring, or file for an encrypted file in the data directory |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
