---
title: "gofi playlist move"
linkTitle: "move"
description: "Move an entry of a playlist to another position"
type: docs
---

Move an entry of a playlist to another position

Move the entry at position FROM, as playlist show lists it, to position TO.

## Usage

```text
gofi playlist move NAME... FROM TO [flags]
```

## Examples

```bash
gofi playlist move Road Trip 7 1
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
