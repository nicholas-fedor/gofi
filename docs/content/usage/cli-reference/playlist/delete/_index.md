---
title: "gofi playlist delete"
linkTitle: "delete"
description: "Delete a playlist"
type: docs
---

Delete a playlist after asking on the terminal. --yes deletes without asking.

## Usage

```text
gofi playlist delete NAME... [flags]
```

## Examples

```bash
gofi playlist delete Road Trip
gofi playlist delete Road Trip --yes
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-y`, `--yes` | bool | | Delete without asking |
