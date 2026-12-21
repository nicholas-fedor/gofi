---
title: "gofi queue move"
linkTitle: "move"
description: "Move a queue entry by OFFSET places"
type: docs
---

Move a queue entry by OFFSET places

## Usage

```text
gofi queue move ID OFFSET [flags]
```

## Examples

```bash
gofi queue move 12 2
gofi queue move 12 -- -1    # -- keeps -1 from reading as a flag
```
