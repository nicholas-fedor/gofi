---
title: "gofi theme import"
linkTitle: "import"
description: "Import a gofi, Ghostty, base16 or base24 theme"
type: docs
---

Import a gofi, Ghostty, base16 or base24 theme

## Usage

```text
gofi theme import PATH [flags]
```

## Examples

```bash
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
gofi theme import tomorrow-night.yaml --keep-original
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--keep-original` | bool | | Keep the file's colours as they are, without the changes for contrast |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
