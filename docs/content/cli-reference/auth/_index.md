---
title: "gofi auth"
linkTitle: "auth"
description: "Set up and check where credentials are stored"
type: docs
---

Set up and check where credentials are stored

## Usage

```text
gofi auth [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi auth init](/cli-reference/auth/init/) | Choose the OS keyring or an encrypted file for credentials |
| [gofi auth status](/cli-reference/auth/status/) | Show where credentials are stored and whether that store works |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
