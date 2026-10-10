---
title: "gofi radio add"
linkTitle: "add"
description: "Add a station by its stream URL"
type: docs
---

Add a station by its stream URL

## Usage

```text
gofi radio add NAME URL [flags]
```

## Examples

```bash
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio add FIP https://icecast.radiofrance.fr/fip-midfi.mp3 --genre "Jazz / eclectic" --country FR
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--country` | string | | Two-letter country code of the station, such as US |
| `--genre` | string | | Genre of the station, such as "Ambient / downtempo" |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
