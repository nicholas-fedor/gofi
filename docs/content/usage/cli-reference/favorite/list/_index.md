---
title: "gofi favorite list"
linkTitle: "list"
description: "List your favorites"
type: docs
---

List your favorites. The newest comes first. --kind lists one kind only.

## Usage

```text
gofi favorite list [flags]
```

## Examples

```bash
gofi favorite list
gofi favorite list --kind album
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-k`, `--kind` | string | | List only one kind: track, album, artist, or station |
