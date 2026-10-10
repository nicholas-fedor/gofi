---
title: "gofi library scan"
linkTitle: "scan"
description: "Index the folders in library.paths, or the OS music folder"
type: docs
---

Index the folders in library.paths, or the OS music folder

## Usage

```text
gofi library scan [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
