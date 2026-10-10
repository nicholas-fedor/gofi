---
title: "gofi source add jellyfin"
linkTitle: "jellyfin"
description: "Add a Jellyfin server, with a password or a Quick Connect code"
type: docs
---

Add a Jellyfin server, with a password or a Quick Connect code

## Usage

```text
gofi source add jellyfin NAME URL [flags]
```

## Examples

```bash
gofi source add jellyfin den https://jellyfin.example.com --user nick
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--quick-connect` | bool | | Sign in with a code you approve in Jellyfin's Quick Connect instead of a password |
| `-u`, `--user` | string | | Account name on the server, for a password login |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
