---
title: "gofi radio browse"
linkTitle: "browse"
description: "List the tags, countries or languages of radio-browser.info's stations"
type: docs
---

List the tags, countries or languages of radio-browser.info's stations

List the tags, the countries or the languages of radio-browser.info's working stations. Each shows how many stations have it, most first. Pass one to gofi radio search with --tag, --country or --language.

## Usage

```text
gofi radio browse tags|countries|languages [flags]
```

## Examples

```bash
gofi radio browse tags --limit 30
gofi radio browse countries
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--limit` | int | | Most entries to list, or 0 for every entry |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
