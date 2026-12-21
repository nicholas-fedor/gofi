---
title: "gofi seek"
linkTitle: "seek"
description: "Seek to a position or by an offset"
type: docs
---

Seek to a position or by an offset

## Usage

```text
gofi seek POSITION [flags]
```

## Examples

```bash
gofi seek 1:30
gofi seek +10s
gofi seek -- -15s    # -- keeps a negative offset from reading as a flag
```
