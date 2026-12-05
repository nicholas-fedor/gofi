---
title: "gofi config reset"
linkTitle: "reset"
description: "Restore a setting, or every setting, to its default"
type: docs
---

Restore a setting, or every setting, to its default

## Usage

```text
gofi config reset [KEY] [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
