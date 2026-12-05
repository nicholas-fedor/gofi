---
title: "gofi favorite add"
linkTitle: "add"
description: "Mark the track playing, its album or artist, or a station as a favorite"
type: docs
---

Mark the track playing, its album or artist, or a station as a favorite

Mark the track playing, its album or artist, or a station as a favorite. --current takes the track playing, or the one a stopped queue is on. While a radio station plays, it takes the station. While gofi is closed, it is the one in the queue gofi resumes. --album and --artist take that track's album or artist instead. --station takes one of your radio stations by its name.

## Usage

```text
gofi favorite add --current [--album | --artist] | --station NAME [flags]
```

## Examples

```bash
gofi favorite add --current
gofi favorite add --current --album
gofi favorite add --station "Groove Salad"
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--album` | bool | | With --current, the album of the track playing |
| `--artist` | bool | | With --current, the artist of the track playing |
| `-c`, `--current` | bool | | The track playing, or the one the queue stopped on |
| `-s`, `--station` | string | | One of your radio stations, by its name |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
