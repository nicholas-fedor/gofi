---
title: "gofi source search"
linkTitle: "search"
description: "Put a music server, or local for the music folders, in search or leave it out"
type: docs
---

Put a music server, or local for the music folders, in search or leave it out

## Usage

```text
gofi source search NAME on|off [flags]
```

## Examples

```bash
gofi source search plex off
gofi source search local on
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
