---
title: "gofi favorite add"
linkTitle: "add"
description: "Add a favorite"
type: docs
---

Add a favorite. --current takes the current track or station. --album and --artist take its album or artist instead. --station takes one of your radio stations.

## Usage

```text
gofi favorite add --current [--album | --artist] | --station NAME [flags]
```

## Examples

```bash
gofi favorite add --current
gofi favorite add --current --album
gofi favorite add --station "Groove Salad"
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--album` | bool | | Use the album of the current track |
| `--artist` | bool | | Use the artist of the current track |
| `-c`, `--current` | bool | | Use the current track or station |
| `-s`, `--station` | string | | Name of one of your radio stations |
