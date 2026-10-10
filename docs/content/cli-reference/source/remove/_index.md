---
title: "gofi source remove"
linkTitle: "remove"
description: "Remove a music server, its credentials and its songs in the queue"
type: docs
---

Remove a music server, its credentials and its songs in the queue

## Usage

```text
gofi source remove NAME [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
