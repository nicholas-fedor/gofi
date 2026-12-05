---
title: "gofi scrobble status"
linkTitle: "status"
description: "Show which services are linked and how many plays wait for each"
type: docs
---

Show which services are linked and how many plays wait for each

## Usage

```text
gofi scrobble status [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
