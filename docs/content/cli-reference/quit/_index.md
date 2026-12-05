---
title: "gofi quit"
linkTitle: "quit"
description: "Stop gofi serve, the background service"
type: docs
---

Stop gofi serve, the background service

## Usage

```text
gofi quit [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
