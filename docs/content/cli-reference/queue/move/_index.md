---
title: "gofi queue move"
linkTitle: "move"
description: "Move a queue entry down by OFFSET places, or up when OFFSET is negative"
type: docs
---

Move a queue entry down by OFFSET places, or up when OFFSET is negative

## Usage

```text
gofi queue move ID OFFSET [flags]
```

## Examples

```bash
gofi queue move 12 2
gofi queue move 12 -- -1    # -- keeps -1 from reading as a flag
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
