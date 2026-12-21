---
title: "gofi theme import"
linkTitle: "import"
description: "Import a gofi, Ghostty, base16, or base24 theme"
type: docs
---

Import a gofi, Ghostty, base16, or base24 theme

## Usage

```text
gofi theme import PATH [flags]
```

## Examples

```bash
gofi theme import ~/.config/ghostty/themes/rose-pine-moon
gofi theme import tomorrow-night.yaml --keep-original
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--keep-original` | bool | | Keep the file's colours without the changes for contrast |
