---
title: "gofi favorite remove"
linkTitle: "remove"
description: "Remove a favorite"
type: docs
---

Remove a favorite. --current takes the current track or station. --album and --artist take its album or artist instead. --station takes one of your radio stations.

## Usage

```text
gofi favorite remove --current [--album | --artist] | --station NAME [flags]
```

## Examples

```bash
gofi favorite remove --current
gofi favorite remove --current --album
gofi favorite remove --station "Groove Salad"
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--album` | bool | | Use the album of the current track |
| `--artist` | bool | | Use the artist of the current track |
| `-c`, `--current` | bool | | Use the current track or station |
| `-s`, `--station` | string | | Name of one of your radio stations |
