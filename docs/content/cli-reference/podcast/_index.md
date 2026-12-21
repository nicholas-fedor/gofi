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
| [gofi podcast add](add/) | Subscribe to a podcast by its feed URL |
| [gofi podcast episodes](episodes/) | List a podcast's episodes, newest first |
| [gofi podcast export](export/) | Write the podcasts to an OPML subscription list, or to standard output for - |
| [gofi podcast import](import/) | Subscribe to every podcast of an OPML subscription list |
| [gofi podcast list](list/) | List the podcasts |
| [gofi podcast play](play/) | Play an episode in the running gofi, where it stopped |
| [gofi podcast refresh](refresh/) | Fetch the feed of a podcast, or of every podcast |
| [gofi podcast remove](remove/) | Unsubscribe from a podcast |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
