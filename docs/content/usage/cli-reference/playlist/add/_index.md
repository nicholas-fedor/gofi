---
title: "gofi playlist add"
linkTitle: "add"
description: "Add the current track or the whole queue to a playlist"
type: docs
---

Add the current track or the whole queue to the end of a playlist. The command leaves out radio stations.

## Usage

```text
gofi playlist add NAME... --current | --queue [flags]
```

## Examples

```bash
gofi playlist add Road Trip --current
gofi playlist add Road Trip --queue
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-c`, `--current` | bool | | Add the current track |
| `-q`, `--queue` | bool | | Add every track in the queue in play order |
