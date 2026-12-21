---
title: "gofi history"
linkTitle: "history"
description: "List what you played recently"
type: docs
---

List what you played recently. The newest comes first. A play counts after 30 seconds. A shorter track counts at its end.

## Usage

```text
gofi history [flags]
gofi history [command]
```

## Examples

```bash
gofi history
gofi history --limit 10
```

## Commands

| Command | Description |
| --- | --- |
| [gofi history clear](clear/) | Delete every play from the history |

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-n`, `--limit` | int | `50` | Most plays to list (0 lists all) |
