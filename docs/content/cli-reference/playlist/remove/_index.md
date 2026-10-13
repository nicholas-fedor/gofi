---
title: "gofi playlist remove"
linkTitle: "remove"
description: "Remove entries from a playlist by their positions"
type: docs
---

Remove entries from a playlist by their positions

Remove entries from a playlist by the positions playlist show lists. The positions are the numbers at the end, so quote a name that ends in a number.

## Usage

```text
gofi playlist remove NAME... POSITION... [flags]
```

## Examples

```bash
gofi playlist remove Road Trip 3 5
gofi playlist remove "Top 40" 1
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
