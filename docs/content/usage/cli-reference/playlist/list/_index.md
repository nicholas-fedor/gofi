---
title: "gofi playlist list"
linkTitle: "list"
description: "List the playlists"
type: docs
---

List your playlists. --sort changes their order.

## Usage

```text
gofi playlist list [flags]
```

## Examples

```bash
gofi playlist list
gofi playlist list --sort name
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--sort` | string | `added` | Order of the playlists: added, name, changed, or tracks |
