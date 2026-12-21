---
title: "gofi podcast add"
linkTitle: "add"
description: "Subscribe to a podcast by its feed URL"
type: docs
---

Subscribe to a podcast by its feed URL.

Pass - for a private feed. gofi then asks for the URL without showing it. Add --private when the token is in the path of the URL. Quit gofi before you add a private feed.

## Usage

```text
gofi podcast add URL | - [flags]
```

## Examples

```bash
gofi podcast add https://feeds.example.com/song-exploder.xml
gofi podcast add -
gofi podcast add - --private
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--private` | bool | | Mark a feed as private when its token is in the path (with -) |
