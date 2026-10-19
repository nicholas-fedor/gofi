---
title: "gofi serve"
linkTitle: "serve"
description: "Run gofi in the background without the TUI"
type: docs
---

Run gofi in the background without the TUI

Run gofi in the background without the TUI.

Playback and scrobbling keep running, and the gofi commands control it. On Linux and macOS, gofi
run in a terminal opens the TUI on it. On Linux it also shows in the desktop's media controls and
system tray and shows notifications, and the gofi systemd user service runs it where systemd runs
the session.

It runs until it is stopped: with gofi quit, Q in its TUI, Quit gofi in the tray, systemctl --user
stop gofi, or ctrl+c in the terminal it runs in.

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
