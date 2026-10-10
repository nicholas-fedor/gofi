---
title: "gofi config export"
linkTitle: "export"
description: "Write settings as TOML to FILE, or to standard output without one or for -"
type: docs
---

Write settings as TOML to FILE, or to standard output without one or for -

## Usage

```text
gofi config export [FILE] [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
