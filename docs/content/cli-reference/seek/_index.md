---
title: "gofi seek"
linkTitle: "seek"
description: "Seek to a position such as 1:30, or by an offset such as +10s"
type: docs
---

Seek to a position such as 1:30, or by an offset such as +10s

## Usage

```text
gofi seek POSITION [flags]
```

## Examples

```bash
gofi seek 1:30
gofi seek +10s
gofi seek -- -15s    # -- keeps a negative offset from reading as a flag
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
