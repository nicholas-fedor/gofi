---
title: "gofi playlist list"
linkTitle: "list"
description: "List the playlists"
type: docs
---

List the playlists

List the playlists, the newest first. Pass --sort to list them in another order the Playlists view offers, as its help names them.

## Usage

```text
gofi playlist list [flags]
```

## Examples

```bash
gofi playlist list
gofi playlist list --sort name
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--sort` | string | `added` | Order of the playlists: added, name, changed or tracks |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
