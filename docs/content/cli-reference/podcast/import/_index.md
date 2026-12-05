---
title: "gofi podcast import"
linkTitle: "import"
description: "Subscribe to every podcast of an OPML subscription list"
type: docs
---

Subscribe to every podcast of an OPML subscription list

Subscribe to every podcast of an OPML subscription list, such as another podcast app exports. A private feed in the list, whose URL has a user name or a query string, keeps its URL in the secrets store, and is added while gofi is closed.

## Usage

```text
gofi podcast import OPML [flags]
```

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
