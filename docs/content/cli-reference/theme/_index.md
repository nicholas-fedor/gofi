---
title: "gofi theme"
linkTitle: "theme"
description: "Import and export themes"
type: docs
---

Import and export themes

## Usage

```text
gofi theme [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi theme export](/cli-reference/theme/export/) | Write a theme as gofi TOML, to PATH or to standard output |
| [gofi theme import](/cli-reference/theme/import/) | Import a gofi, Ghostty, base16 or base24 theme |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
