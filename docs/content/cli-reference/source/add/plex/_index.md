---
title: "gofi source add plex"
linkTitle: "plex"
description: "Add a Plex Media Server, approving gofi on plex.tv"
type: docs
---

Add a Plex Media Server, approving gofi on plex.tv

## Usage

```text
gofi source add plex NAME [flags]
```

## Examples

```bash
gofi source add plex den
gofi source add plex den --server "Living Room"
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--server` | string | | Server to add when the Plex account has several |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
