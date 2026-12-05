---
title: "gofi queue clear"
linkTitle: "clear"
description: "Remove every queue entry except the current one"
type: docs
---

Remove every queue entry except the current one

## Usage

```text
gofi queue clear [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
