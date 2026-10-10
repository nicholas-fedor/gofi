---
title: "gofi version"
linkTitle: "version"
description: "Print application version"
type: docs
---

Print application version

Display the current version of gofi, including commit SHA and build details
if available.

The default output is a single line with name and version.
Use --verbose for multi-line detailed output, or --json for structured data.

## Usage

```text
gofi version [flags]
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--json` | bool | | Output version information in JSON format |
| `-v`, `--verbose` | bool | | Output detailed version information |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
