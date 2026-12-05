---
title: "gofi podcast"
linkTitle: "podcast"
description: "Add, list, refresh, play and remove podcasts"
type: docs
---

Add, list, refresh, play and remove podcasts

Subscribe to podcasts by their RSS or Atom feed and play their episodes, each from where it stopped. While gofi runs, it refreshes the feeds every podcasts.refresh_hours hours.

## Usage

```text
gofi podcast [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi podcast add](/cli-reference/podcast/add/) | Subscribe to a podcast by its feed URL |
| [gofi podcast episodes](/cli-reference/podcast/episodes/) | List a podcast's episodes, newest first |
| [gofi podcast export](/cli-reference/podcast/export/) | Write the podcasts to an OPML subscription list, or to standard output for - |
| [gofi podcast import](/cli-reference/podcast/import/) | Subscribe to every podcast of an OPML subscription list |
| [gofi podcast list](/cli-reference/podcast/list/) | List the podcasts |
| [gofi podcast play](/cli-reference/podcast/play/) | Play an episode in the running gofi, where it stopped |
| [gofi podcast refresh](/cli-reference/podcast/refresh/) | Fetch the feed of a podcast, or of every podcast |
| [gofi podcast remove](/cli-reference/podcast/remove/) | Unsubscribe from a podcast |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
