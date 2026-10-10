---
title: "gofi podcast add"
linkTitle: "add"
description: "Subscribe to a podcast by its feed URL"
type: docs
---

Subscribe to a podcast by its feed URL

## Usage

```text
gofi podcast add URL [flags]
```

## Examples

```bash
gofi podcast add https://feeds.example.com/song-exploder.xml
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
