---
title: "gofi playlist show"
linkTitle: "show"
description: "List a playlist's entries, with their positions"
type: docs
---

List a playlist's entries, with their positions

List a playlist's entries, with the positions playlist remove and move take, and why an entry cannot play when it cannot: source removed, or missing.

## Usage

```text
gofi playlist show NAME... [flags]
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
