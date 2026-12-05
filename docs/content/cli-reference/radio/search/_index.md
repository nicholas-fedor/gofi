---
title: "gofi radio search"
linkTitle: "search"
description: "Find stations in radio-browser.info"
type: docs
---

Find stations in radio-browser.info

Find working stations in radio-browser.info, the community station directory, by a part of their name and the filters given. The table shows each station's name, codec, bitrate, country, first tags and an ID that gofi radio add --from-browser takes. With no query and no filter, it lists the stations with the most votes. With --order clicks it lists those started most in the last day.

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
| `--codec` | string | | Only stations streaming this codec, such as MP3 or FLAC |
| `--country` | string | | Only stations from this country: a two-letter code, such as FR, or part of its name |
| `--language` | string | | Only stations in this language, such as french |
| `--limit` | int | `20` | Most stations to list, from 1 to 1000 |
| `--order` | string | `votes` | Sort by votes or clicks, most first, or by name |
| `--tag` | string | | Only stations with this tag, such as jazz |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
