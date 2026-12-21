---
title: "gofi playlist play"
linkTitle: "play"
description: "Play a playlist in the running gofi"
type: docs
---

Replace the running gofi's queue with a playlist and play it. --shuffle turns shuffle on and starts at a random track.

## Usage

```text
gofi playlist play NAME... [flags]
```

## Examples

```bash
gofi playlist play Road Trip
gofi playlist play Road Trip --shuffle
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-s`, `--shuffle` | bool | | Turn shuffle on and start at a random track |
