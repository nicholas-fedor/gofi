---
title: "gofi radio import"
linkTitle: "import"
description: "Add every station of an M3U or PLS playlist"
type: docs
---

Add every station of an M3U or PLS playlist

## Usage

```text
gofi radio import PLAYLIST [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
