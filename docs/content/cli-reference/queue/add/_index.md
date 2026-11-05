---
title: "gofi queue add"
linkTitle: "add"
description: "Add files and folders to the end of the queue"
type: docs
---

Add files and folders to the end of the queue

Add files and folders to the end of the queue. A folder stands for the audio files a scan of the music folders would index in it, in name order.

## Usage

```text
gofi queue add PATH... [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
