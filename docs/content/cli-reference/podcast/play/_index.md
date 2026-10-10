---
title: "gofi podcast play"
linkTitle: "play"
description: "Play an episode in the running gofi, where it stopped"
type: docs
---

Play an episode in the running gofi, where it stopped

Play an episode in the running gofi, from where it stopped. EPISODE is its number in podcast episodes, 1 for the newest, or its title. Without it, the newest episode stopped partway plays, else the newest one not finished.

## Usage

```text
gofi podcast play NAME [EPISODE] [flags]
```

## Examples

```bash
gofi podcast play "Song Exploder"
gofi podcast play "Song Exploder" 3
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
