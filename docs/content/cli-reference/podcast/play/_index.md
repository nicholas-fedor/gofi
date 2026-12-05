---
title: "gofi podcast play"
linkTitle: "play"
description: "Play an episode in the running gofi, where it stopped"
type: docs
---

Play an episode in the running gofi, where it stopped

Play an episode of a podcast in the running gofi, from where it stopped. --episode names it by its title or its number in podcast episodes, where 1 is the newest. Without it, the newest episode stopped partway plays, else the newest one not finished.

## Usage

```text
gofi podcast play NAME... [flags]
```

## Examples

```bash
gofi podcast play Song Exploder
gofi podcast play Song Exploder --episode 3
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-e`, `--episode` | string | | Episode to play, by its title or its number in podcast episodes (1 is the newest) |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
