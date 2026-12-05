---
title: "gofi version"
linkTitle: "version"
description: "Print gofi's version"
type: docs
---

Print gofi's version

Print gofi's name and version on one line. --verbose prints them with the commit, the build time, the Go version, the OS and the architecture, one per line. --json prints the same as JSON.

## Usage

```text
gofi version [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--json` | bool | | Print the version details as JSON |
| `-v`, `--verbose` | bool | | Print the version details one per line |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
