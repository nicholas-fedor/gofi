---
title: "gofi config set"
linkTitle: "set"
description: "Change a setting"
type: docs
---

Change a setting. A list takes one value per argument. A negative number needs -- before it.

## Usage

```text
gofi config set KEY VALUE... [flags]
```

## Examples

```bash
gofi config set audio.replaygain album
gofi config set local.paths ~/Music /mnt/music
gofi config set audio.replaygain_preamp -- -3
```
