---
title: "gofi scrobble"
linkTitle: "scrobble"
description: "Link ListenBrainz and Last.fm, and see what plays wait for them"
type: docs
---

Link ListenBrainz and Last.fm, and see what plays wait for them

## Usage

```text
gofi scrobble [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi scrobble lastfm](/cli-reference/scrobble/lastfm/) | Link Last.fm |
| [gofi scrobble listenbrainz](/cli-reference/scrobble/listenbrainz/) | Link ListenBrainz |
| [gofi scrobble logout](/cli-reference/scrobble/logout/) | Unlink a service and drop the plays waiting for it |
| [gofi scrobble status](/cli-reference/scrobble/status/) | Show which services are linked and how many plays wait for each |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
