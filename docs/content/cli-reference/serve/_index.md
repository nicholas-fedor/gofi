---
title: "gofi serve"
linkTitle: "serve"
description: "Run gofi in the background without the TUI"
type: docs
---

Run gofi in the background without the TUI

Run gofi in the background without the TUI, as the gofi systemd user service does.

Playback, the media controls, notifications and scrobbling keep running, and the gofi commands
control it. It runs until it is stopped, such as with systemctl --user stop gofi.

## Usage

```text
gofi serve [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
