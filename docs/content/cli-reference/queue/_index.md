---
title: "gofi queue"
linkTitle: "queue"
description: "List the queue"
type: docs
---

List the queue

## Usage

```text
gofi queue [flags]
gofi queue [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi queue add](/cli-reference/queue/add/) | Add files and folders to the end of the queue |
| [gofi queue clear](/cli-reference/queue/clear/) | Remove every queue entry except the current one |
| [gofi queue jump](/cli-reference/queue/jump/) | Play a queue entry by the ID gofi queue lists |
| [gofi queue move](/cli-reference/queue/move/) | Move a queue entry down by OFFSET places, or up when OFFSET is negative |
| [gofi queue remove](/cli-reference/queue/remove/) | Remove a queue entry by the ID gofi queue lists |
| [gofi queue reshuffle](/cli-reference/queue/reshuffle/) | Shuffle the queue entries up next once |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
