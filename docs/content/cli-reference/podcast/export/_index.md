---
title: "gofi podcast export"
linkTitle: "export"
description: "Write the podcasts as an OPML subscription list, or to standard output for -"
type: docs
---

Write the podcasts as an OPML subscription list, or to standard output for -

## Usage

```text
gofi podcast export OPML [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
