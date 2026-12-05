---
title: "gofi sleep"
linkTitle: "sleep"
description: "Pause playback after a while or at the end of the track, or show when"
type: docs
---

Pause playback after a while or at the end of the track, or show when

Pause playback after a while or at the end of the track, or show when. A duration such as 30m or a number of minutes pauses once that time has passed. end stops at the end of the track that plays, with the queue kept at the next entry. off turns the timer off.

## Usage

```text
gofi sleep [DURATION|MINUTES|end|off] [flags]
```

## Examples

```bash
gofi sleep 30m
gofi sleep 45
gofi sleep end
gofi sleep off
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
