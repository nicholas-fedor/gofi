---
title: Internet Radio
description: Find, save, and import radio stations
weight: 7
---

Press `6` for your stations.

| Key     | Does                          |
|---------|-------------------------------|
| `enter` | Play the station              |
| `n`     | Add a station by its address  |
| `b`     | Browse radio-browser.info     |
| `i`     | Import an M3U or PLS playlist |
| `e`     | Edit or remove the station    |
| `*`     | Mark it as a favorite         |

## Finding Stations

[radio-browser.info](https://www.radio-browser.info) is a community directory of stations. Press `b` to search it and filter by tag, country, language, or codec. `enter` plays a station and `a` saves it.

From the shell, add a station by the ID that a search shows.

```bash
gofi radio search groove salad
gofi radio search --tag jazz --country FR --order clicks
gofi radio add --from-browser 960e57c5
```

`gofi radio browse tags` lists the tags you can filter by. It takes `countries` and `languages` too.

## Adding a Station by Address

```bash
gofi radio add "Night Owl" https://radio.example.com/stream.mp3
gofi radio import stations.m3u
gofi radio list
gofi radio play Night Owl
gofi radio remove Night Owl
```

The address must be the stream itself. If you have a link to a `.m3u` or `.pls` file, download the file and import it.

## Supported Streams

| Stream                                        | Decoder       |
|-----------------------------------------------|---------------|
| MP3, Ogg Vorbis, FLAC, WAV                    | Built in      |
| AAC, MP4, Opus, WebM                          | ffmpeg        |
| HLS with MP3 segments                         | Built in      |
| HLS with AAC or MPEG-TS segments              | ffmpeg        |
| HLS with encrypted or fragmented MP4 segments | Not supported |

Radio is live. You cannot seek in it. Resuming after a pause plays what is on air at that moment.

gofi tries for up to 2 minutes to reconnect a stream that drops.

## Play Reports

Playing a station from radio-browser.info reports its ID to the directory. The directory uses the reports to rank its stations. gofi does not report stations you add by address.

This turns the reports off.

```bash
gofi config set radio.report_clicks false
```
