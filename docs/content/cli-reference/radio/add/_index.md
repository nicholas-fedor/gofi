---
title: "gofi radio add"
linkTitle: "add"
description: "Add a station by its stream URL, or one radio-browser.info lists"
type: docs
---

Add a station by its stream URL, or one radio-browser.info lists

Add a station by its name and stream URL. Or pick one radio-browser.info lists with --from-browser and either the ID gofi radio search shows or the station's full ID. A station picked from radio-browser keeps its genre, country, codec, bitrate, homepage and logo. It keeps its name too, unless NAME gives another. Each play of it tells radio-browser the station was started. The logo shows in the cover's place while the station's stream names no art.

## Usage

```text
gofi radio add NAME URL | --from-browser ID [NAME] [flags]
```

## Examples

```bash
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio add FIP https://icecast.radiofrance.fr/fip-midfi.mp3 --genre "Jazz / eclectic" --country FR
gofi radio search groove salad
gofi radio add --from-browser 960e57c5
gofi radio add --from-browser 960e57c5 "Groove Salad"
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--country` | string | | Two-letter country code of the station, such as US |
| `--from-browser` | string | | Add the radio-browser.info station with this ID, as gofi radio search shows it, in place of a URL |
| `--genre` | string | | Genre of the station, such as "Ambient / downtempo" |
| `--logo` | string | | Link to the station's logo, shown while its stream names no art |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
