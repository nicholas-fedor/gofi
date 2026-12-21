---
title: "gofi theme export"
linkTitle: "export"
description: "Write a theme as gofi TOML, to PATH or to standard output"
type: docs
---

Write a theme as gofi TOML, to PATH or to standard output

## Usage

```text
gofi theme export NAME [PATH] [flags]
```

## Examples

```bash
gofi theme export catppuccin-mocha
gofi theme export rose-pine-moon-2 ~/rose.toml
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
