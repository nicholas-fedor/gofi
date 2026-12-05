---
title: "gofi playlist"
linkTitle: "playlist"
description: "Create, edit and play your own playlists"
type: docs
---

Create, edit and play your own playlists

Keep playlists of your own in gofi, mixing tracks and podcast episodes from any source. A playlist's name joins the words you give it. An entry stays when its source is gone, such as a removed server or a moved file. It shows as unavailable, and the playlist passes over it when it plays.

## Usage

```text
gofi playlist [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi playlist add](/cli-reference/playlist/add/) | Add the playing track, or the whole queue, to a playlist |
| [gofi playlist create](/cli-reference/playlist/create/) | Create an empty playlist |
| [gofi playlist delete](/cli-reference/playlist/delete/) | Delete a playlist |
| [gofi playlist list](/cli-reference/playlist/list/) | List the playlists |
| [gofi playlist move](/cli-reference/playlist/move/) | Move an entry of a playlist to another position |
| [gofi playlist play](/cli-reference/playlist/play/) | Play a playlist in the running gofi |
| [gofi playlist remove](/cli-reference/playlist/remove/) | Remove entries from a playlist by their positions |
| [gofi playlist rename](/cli-reference/playlist/rename/) | Rename a playlist |
| [gofi playlist show](/cli-reference/playlist/show/) | List a playlist's entries, with their positions |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
