---
title: "gofi playlist add"
linkTitle: "add"
description: "Add the playing track, or the whole queue, to a playlist"
type: docs
---

Add the playing track, or the whole queue, to a playlist

Add the playing track, or every track in the queue in play order, to the end of a playlist. While gofi is closed, they come from the queue it resumes. Radio stations are left out.

## Usage

```text
gofi playlist add NAME... --current | --queue [flags]
```

## Examples

```bash
gofi playlist add Road Trip --current
gofi playlist add Road Trip --queue
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-c`, `--current` | bool | | Add the track playing, or the one the queue stopped on |
| `-q`, `--queue` | bool | | Add every track in the queue, in play order |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
