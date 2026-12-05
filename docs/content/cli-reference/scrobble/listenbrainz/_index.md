---
title: "gofi scrobble listenbrainz"
linkTitle: "listenbrainz"
description: "Link ListenBrainz"
type: docs
---

Link ListenBrainz

## Usage

```text
gofi scrobble listenbrainz [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi scrobble listenbrainz login](/cli-reference/scrobble/listenbrainz/login/) | Link ListenBrainz with the user token from listenbrainz.org/settings |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
