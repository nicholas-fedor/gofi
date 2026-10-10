---
title: Internet radio
description: Save stations by their stream URL, find them on radio-browser.info, import playlists, play them in the Radio view, and how gofi reconnects a dropped stream
weight: 5
---

gofi plays internet radio stations that you save by their stream URL, or find in the radio-browser.info directory. It shows the song a station names in its stream, and reconnects when a stream drops.

## Adding stations

```bash
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio add "Night Owl" https://radio.example.com/stream.mp3 --genre jazz --country US
```

`gofi radio add` saves the station without contacting it, and prints `Added Groove Salad.` A name is 1 to 100 characters and must be new, and the URL must start with `http://` or `https://`. `--genre` and `--country`, a two-letter code, are optional. The codec, the bitrate and a missing genre fill in from the stream the first time the station plays.

These commands work whether gofi runs or not, and a running gofi's Radio view shows the change at once. In the TUI, **+ Radio** on the first run's Welcome screen adds a station by its name and stream URL. To find a station's stream URL, [search radio-browser.info](#finding-stations-on-radio-browserinfo).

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

## Finding stations on radio-browser.info

[radio-browser.info](https://www.radio-browser.info) is a community directory of internet radio stations. `gofi radio search` finds stations in it, and `gofi radio add --from-browser` adds one with what the directory knows of it.

### Searching

```console
$ gofi radio search groove salad --limit 5
NAME                                    CODEC    BITRATE   COUNTRY  TAGS                             ID
SomaFM Groove Salad (128k MP3)          MP3      128 kbps  US       ambient, chillout, downtempo     960cf833
SomaFM Groove Salad (128k AAC)          AAC      128 kbps  US       ambient, chillout, downtempo     962aa032
SomaFM Groove Salad (HLS FLAC)          MP4 HLS            US       ambient, chillout, downtempo     000f6a5e
Soma FM Groove Salad 320K AAC HLS       MP4 HLS            US       groove, hls, somafm              608bc971
SomaFM Groove Salad Classic (128k MP3)  MP3      160 kbps  US       ambient, downtempo, early 2000s  e6fa9a8a
```

The words match part of a station's name, and these flags narrow the search:

| Flag         | Keeps the stations                                                      |
|--------------|-------------------------------------------------------------------------|
| `--tag`      | With this tag, such as `jazz`                                           |
| `--country`  | From this country: a two-letter code, such as `FR`, or part of its name |
| `--language` | In this language, such as `french`                                      |
| `--codec`    | Streaming this codec, such as `MP3` or `FLAC`                           |

`--order` sorts by `votes`, the default, or `clicks`, most first, or by `name`. `--limit` shows up to 20 stations by default, and takes 1 to 1000. With no words and no flag, the search lists the stations with the most votes, or with `--order clicks` the ones started most in the last day. The directory lists only the stations its checks found working. A search that finds nothing prints `No stations found.`

A station whose codec reads `HLS`, such as `MP4 HLS`, streams HLS, which gofi does not [play](#formats). Pick another stream of it.

### Browsing the directory

```console
$ gofi radio browse tags --limit 5
TAG    STATIONS
pop    5801
music  4746
rock   2999
news   2781
radio  2303
```

`gofi radio browse tags`, `countries` or `languages` lists the directory's tags, countries or languages, with how many working stations each has, most first. `--limit` shows only the first ones. Countries come with their two-letter code. Pass what you find to `gofi radio search` with `--tag`, `--country` or `--language`.

### Adding a station from the directory

```console
$ gofi radio add --from-browser 960cf833
Added SomaFM Groove Salad (128k MP3).
$ gofi radio list
SomaFM Groove Salad (128k MP3)  ambient / chillout  MP3  128 kbps  US  https://ice6.somafm.com/groovesalad-128-mp3
```

`--from-browser` takes the ID a search showed, in place of the name and URL. The station keeps the directory's name, unless you give another after the ID, as in `gofi radio add --from-browser 960cf833 "Groove Salad"`. It also takes the directory's country, codec, bitrate and homepage, and a genre made of its first two tags. `--genre` and `--country` set your own instead. Like any `gofi radio add`, it works whether gofi runs or not, and a running gofi's Radio view shows the station at once.

The ID column shows the first 8 characters of each station's ID, or more when two stations of the search share them. gofi keeps the full IDs of the last search that found stations in `$XDG_CACHE_HOME/gofi/radio-search.json`, readable by you only, so the short ID names a station of that search. The first 4 characters are enough when only one station of the search starts with them. A station's full ID works without a search. An ID that names no station of the last search gives `no station of the last search has that id: search again, or give the station's full id`, and one that starts several gives `several stations of the last search start with that id: give more of it`.

### What radio-browser.info sees

gofi finds the directory's servers through DNS, tries them in random order, and names itself and its version in each request, such as `gofi/0.1.0`. A search or a browse sends your words and flags, and an add asks for the station by its ID.

Each time a station you added with `--from-browser` starts playing, the running gofi tells radio-browser.info, as the directory asks every app to, so that popular stations rank higher. The request names the station's ID and, like any request, comes from your address. Playing the station anew counts as a start, while pausing and resuming it, or a [reconnect](#reconnecting), does not. Stations you add by their URL or import from a playlist never contact the directory, unless you also added the same stream from it, and a gofi that plays none of the stations from it never contacts it at all. There is no setting to turn the clicks off, so to keep a station's plays to yourself, add it by its stream URL instead.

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
