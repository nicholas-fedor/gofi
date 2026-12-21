---
title: "gofi podcast episodes"
linkTitle: "episodes"
description: "List a podcast's episodes"
type: docs
---

List a podcast's episodes. The newest comes first. gofi podcast play takes the number of an episode.

## Usage

```text
gofi podcast episodes NAME... [flags]
```

## Examples

```bash
gofi podcast episodes "Song Exploder" --limit 5
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-n`, `--limit` | int | `20` | Most episodes to list (0 lists all) |
