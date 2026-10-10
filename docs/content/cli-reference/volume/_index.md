---
title: "gofi volume"
linkTitle: "volume"
description: "Set the volume in percent, or change it by an offset such as +5"
type: docs
---

Set the volume in percent, or change it by an offset such as +5

## Usage

```text
gofi volume LEVEL [flags]
```

## Examples

```bash
gofi volume 70
gofi volume +5
gofi volume -- -10    # -- keeps -10 from reading as a flag
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
