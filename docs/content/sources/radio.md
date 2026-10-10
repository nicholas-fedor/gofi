---
title: Internet radio
description: Save stations by their stream URL, import playlists, play them in the Radio view, and how gofi reconnects a dropped stream
weight: 5
---

gofi plays internet radio stations that you save by their stream URL. It shows the song a station names in its stream, and reconnects when a stream drops.

## Adding stations

```bash
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio add "Night Owl" https://radio.example.com/stream.mp3 --genre jazz --country US
```

`gofi radio add` saves the station without contacting it, and prints `Added Groove Salad.` A name is 1 to 100 characters and must be new, and the URL must start with `http://` or `https://`. `--genre` and `--country`, a two-letter code, are optional. The codec, the bitrate and a missing genre fill in from the stream the first time the station plays.

These commands work whether gofi runs or not, and a running gofi's Radio view shows the change at once. In the TUI, **+ Radio** on the first run's Welcome screen adds a station by its name and stream URL.

### Importing a playlist

```bash
gofi radio import stations.m3u
gofi radio import somafm.pls
```

`gofi radio import` adds every station of an M3U or PLS playlist file, and prints how many it added and how many it skipped because their names were already taken. A station takes its name from the playlist's `#EXTINF` or `TitleN` entry, or else from the end of its URL. gofi keeps only `http://` and `https://` entries, once each.

### Listing and removing

```console
$ gofi radio list
Groove Salad          https://ice.somafm.com/groovesalad-128-mp3
```

`gofi radio list` shows each station's name, genre, codec, bitrate, country and URL, by name. The genre, codec, bitrate and country of this new station are still blank. `gofi radio remove NAME` removes a station, and leaves the queue as it is.

## The Radio view

`5` opens the Radio view, a list of your stations by name with the columns **Station**, **Genre**, **Codec**, **kbps**, **Ctry** and **Decoder**. The Decoder column tells you how the station plays:

| Decoder          | Means                                                   |
|------------------|---------------------------------------------------------|
| `✓ native`       | MP3, Ogg Vorbis, FLAC or WAV, which gofi decodes itself |
| `▸ ffmpeg`       | AAC, MP4, Opus or WebM, which play through ffmpeg       |
| `× needs ffmpeg` | The same, with ffmpeg not installed                     |

It stays blank until the station has played once.

| Key      | Does                                   |
|----------|----------------------------------------|
| `enter`  | Plays the station, replacing the queue |
| `a`      | Adds the station to the queue          |
| `ctrl+r` | Reloads the station list               |

> [!NOTE]
> The view's **+ Add station** and **Import M3U/PLS** buttons do nothing. Add and import stations from the shell.

While a station plays, the view shows **NOW STREAMING** below the list, with the song the station names, the station, its format, and how long ago the title changed, such as `title updated 1:12 ago`.

From the shell, `gofi radio play NAME` plays a saved station in the running gofi, replacing the queue.

## Playing a station

A station is live, so the player shows `● LIVE` and how long you have listened, such as `1:12:04 listening`, in place of the progress bar, and the stream's format, such as `MP3 · 128 kbps · ICY`. The title is the song the station names in its stream, with the station's name below it. A station that names no songs shows its own name. When nothing follows the station in the queue, its description shows where the next track would be.

A station cannot seek, and **Previous** is dimmed. In the queue its length reads `live`.

## Reconnecting

When a station's stream drops after it has started, gofi plays silence and reconnects: after 1 second, then after twice as long each time, up to 30 seconds between tries. The player shows `◐ reconnecting` meanwhile. A try that gets no audio within 10 seconds fails. When the station has not answered for 2 minutes, gofi gives up with a **Could not play** toast, and moves on to the next entry in the queue.

A station that fails to open in the first place is not retried.

## Formats

gofi plays a stream by the type the station sends. MP3, Ogg Vorbis, FLAC and WAV streams play natively. AAC, MP4, Opus and WebM streams need [ffmpeg](/playback/output/#formats-that-need-ffmpeg). HLS streams and playlist URLs, such as a `.m3u` link given as the stream URL, do not play. Download the playlist and import the file with `gofi radio import` instead.

## Scrobbling

Radio plays go to ListenBrainz only, when the station names its songs as `Artist - Title`. See [Scrobbling](/scrobbling/#listenbrainz).
