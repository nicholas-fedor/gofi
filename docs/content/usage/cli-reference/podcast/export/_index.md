---
title: "gofi podcast export"
linkTitle: "export"
description: "Export the podcasts to an OPML subscription list"
type: docs
---

Write the podcasts to an OPML subscription list. Pass - to write it to standard output.

The list leaves out private feeds. --with-credentials includes them with their access tokens.

## Usage

```text
gofi podcast export OPML [flags]
```

## Examples

```bash
gofi podcast export podcasts.opml
gofi podcast export podcasts.opml --with-credentials
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--with-credentials` | bool | | Include private feeds with their access tokens |
