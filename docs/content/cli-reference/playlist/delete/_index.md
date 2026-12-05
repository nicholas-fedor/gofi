---
title: "gofi playlist delete"
linkTitle: "delete"
description: "Delete a playlist"
type: docs
---

Delete a playlist

Delete a playlist with its entries, after asking on the terminal. --yes deletes without asking, and without a terminal to ask on, delete needs it. A playlist whose entries change while delete asks is kept.

## Usage

```text
gofi playlist delete NAME... [flags]
```

## Examples

```bash
gofi playlist delete Road Trip
gofi playlist delete Road Trip --yes
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-y`, `--yes` | bool | | Delete without asking |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
