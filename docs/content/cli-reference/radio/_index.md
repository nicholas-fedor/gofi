---
title: "gofi radio"
linkTitle: "radio"
description: "Add, find, list, import, play and remove internet radio stations"
type: docs
---

Add, find, list, import, play and remove internet radio stations

## Usage

```text
gofi radio [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi radio add](add/) | Add a station by its stream URL, or one radio-browser.info lists |
| [gofi radio browse](browse/) | List the tags, countries or languages of radio-browser.info's stations |
| [gofi radio import](import/) | Add every station of an M3U or PLS playlist |
| [gofi radio list](list/) | List the stations |
| [gofi radio play](play/) | Play a station in the running gofi |
| [gofi radio remove](remove/) | Remove a station |
| [gofi radio search](search/) | Find stations in radio-browser.info |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
