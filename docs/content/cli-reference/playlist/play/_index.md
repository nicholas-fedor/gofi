---
title: "gofi playlist play"
linkTitle: "play"
description: "Play a playlist in the running gofi"
type: docs
---

Play a playlist in the running gofi

Replace the running gofi's queue with a playlist and play it from its first track, in the shuffle mode the player is in. --shuffle turns shuffle on and starts at a random track. Entries that cannot play are left out.

## Usage

```text
gofi playlist play NAME... [flags]
```

## Examples

```bash
gofi playlist play Road Trip
gofi playlist play Road Trip --shuffle
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-s`, `--shuffle` | bool | | Turn shuffle on and start at a random track |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
