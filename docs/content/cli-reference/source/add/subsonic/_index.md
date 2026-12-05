---
title: "gofi source add subsonic"
linkTitle: "subsonic"
description: "Add a Navidrome or other Subsonic-compatible server"
type: docs
---

Add a Navidrome or other Subsonic-compatible server

## Usage

```text
gofi source add subsonic NAME URL [flags]
```

## Examples

```bash
gofi source add subsonic home https://music.example.com --user nick
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--api-key` | bool | | Sign in with an API key instead of a password |
| `-u`, `--user` | string | | Account name on the server |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
