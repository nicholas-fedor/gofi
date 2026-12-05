---
title: "gofi playlist create"
linkTitle: "create"
description: "Create an empty playlist"
type: docs
---

Create an empty playlist

## Usage

```text
gofi playlist create NAME... [flags]
```

## Examples

```bash
gofi playlist create Road Trip
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
