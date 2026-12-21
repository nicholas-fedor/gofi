---
title: "gofi radio browse"
linkTitle: "browse"
description: "List the tags, countries, or languages of radio-browser.info's stations"
type: docs
---

List the tags, countries, or languages of radio-browser.info's stations. gofi radio search filters by them with --tag, --country, and --language.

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
| `--limit` | int | | Most entries to list (0 lists all) |
