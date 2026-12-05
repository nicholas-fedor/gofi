---
title: "gofi scrobble logout"
linkTitle: "logout"
description: "Unlink a service and drop the plays waiting for it"
type: docs
---

Unlink a service and drop the plays waiting for it

## Usage

```text
gofi scrobble logout listenbrainz|lastfm [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
