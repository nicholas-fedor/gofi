---
title: "gofi radio add"
linkTitle: "add"
description: "Add a station by its stream URL or from radio-browser.info"
type: docs
---

Add a station by its name and stream URL. --from-browser adds one from radio-browser.info instead. It takes the ID gofi radio search shows.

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
| `--country` | string | | Two-letter country code of the station |
| `--from-browser` | string | | Add the radio-browser.info station with this ID from gofi radio search |
| `--genre` | string | | Genre of the station |
| `--logo` | string | | Link to the station's logo |
