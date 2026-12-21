---
title: "gofi radio search"
linkTitle: "search"
description: "Find stations in radio-browser.info"
type: docs
---

Search the radio-browser.info directory by name and by filters. The default lists the stations with the most votes. gofi radio add --from-browser takes the ID each station shows.

## Usage

```text
gofi radio search [QUERY...] [flags]
```

## Examples

```bash
gofi radio search groove salad
gofi radio search --tag jazz --country FR --order clicks
gofi radio search --codec FLAC --limit 50
gofi radio search
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--codec` | string | | Only stations streaming this codec |
| `--country` | string | | Only stations from this country by name or two-letter code |
| `--language` | string | | Only stations in this language |
| `--limit` | int | `20` | Most stations to list (1 to 1000) |
| `--order` | string | `votes` | Sort by votes, clicks, or name |
| `--tag` | string | | Only stations with this tag |
