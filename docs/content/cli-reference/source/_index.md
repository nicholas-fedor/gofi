---
title: "gofi source"
linkTitle: "source"
description: "Add, edit, list, test and remove music servers, YouTube and SoundCloud, and choose what search asks"
type: docs
---

Add, edit, list, test and remove music servers, YouTube and SoundCloud, and choose what search asks

## Usage

```text
gofi source [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi source add](/cli-reference/source/add/) | Add a music server, YouTube or SoundCloud |
| [gofi source edit](/cli-reference/source/edit/) | Rename a source, or change its address or how it signs in |
| [gofi source list](/cli-reference/source/list/) | List the sources you added |
| [gofi source remove](/cli-reference/source/remove/) | Remove a source, its credentials and its songs in the queue |
| [gofi source search](/cli-reference/source/search/) | Put a source, or local for the music folders, in search or leave it out |
| [gofi source test](/cli-reference/source/test/) | Sign in to a source with its stored credentials |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
