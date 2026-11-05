---
title: "gofi play"
linkTitle: "play"
description: "Play files and folders, or YouTube links, replacing the queue, or resume with neither"
type: docs
---

Play files and folders, or YouTube links, replacing the queue, or resume with neither

Play files and folders, or YouTube links, replacing the queue, or resume with neither. A folder stands for the audio files a scan of the music folders would index in it, in name order.

## Usage

```text
gofi play [PATH...|LINK...] [flags]
```

## Examples

```bash
gofi play ~/Music/Mezzanine
gofi play https://youtu.be/dQw4w9WgXcQ
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
