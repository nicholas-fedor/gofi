---
title: Internet Radio
description: Save stations by their stream URL, find them on radio-browser.info, import playlists, play Icecast, Shoutcast and HLS stations, and how gofi reconnects a dropped stream
weight: 5
---

gofi plays internet radio stations that you save by their stream URL, or find in the radio-browser.info directory. It plays Icecast and Shoutcast streams and HLS stations alike, shows the song a station names in its stream, and reconnects when a stream drops.

## Adding Stations

```bash
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
gofi radio add "Night Owl" https://radio.example.com/stream.mp3 --genre jazz --country US
```

`gofi radio add` saves the station without contacting it, and prints `Added Groove Salad.` A name is 1 to 100 characters and must be new, and the URL must start with `http://` or `https://`. `--genre`, `--country`, a two-letter code, and `--logo`, a link to the station's logo, are optional. The codec, the bitrate and a missing genre fill in from the stream the first time the station plays.

These commands work whether gofi runs or not, and a running gofi's Radio view shows the change at once. In the TUI, the [Radio view](../../usage/tui/radio/) adds, edits, removes and imports stations, and **+ Radio** on the first run's Welcome screen adds one. To find a station's stream URL, [search radio-browser.info](#finding-stations-on-radio-browserinfo).

### Importing a Playlist

```bash
gofi radio import stations.m3u
gofi radio import somafm.pls
```

`gofi radio import` adds every station of an M3U or PLS playlist file, and prints how many it added and how many it skipped because their names were already taken. A station takes its name from the playlist's `#EXTINF` or `TitleN` entry, or else from the end of its URL. gofi keeps only `http://` and `https://` entries, once each. In the TUI, [Import M3U/PLS](../../usage/tui/radio/#importing-a-playlist) reads the same playlists and lets you pick the stations.

### Listing and Removing

```console
$ gofi radio list
Groove Salad          https://ice.somafm.com/groovesalad-128-mp3
```

`gofi radio list` shows each station's name, genre, codec, bitrate, country and URL, by name. The genre, codec, bitrate and country of this new station are still blank. `gofi radio remove NAME` removes a station, and leaves the queue as it is. In the TUI, **Remove** in the [Edit station](../../usage/tui/radio/#editing-and-removing) dialog does the same.

## Finding Stations on radio-browser.info

[radio-browser.info](https://www.radio-browser.info) is a community directory of internet radio stations. `gofi radio search` finds stations in it, and `gofi radio add --from-browser` adds one with what the directory knows of it. In the TUI, [Browse](../../usage/tui/radio/#browse) in the Radio view does both.

### Searching

```console
$ gofi radio search groove salad --limit 5
NAME                                    CODEC    BITRATE   COUNTRY  TAGS                             ID
SomaFM Groove Salad (128k MP3)          MP3      128 kbps  US       ambient, chillout, downtempo     960e57c5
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

`--order` sorts by `votes`, the default, or `clicks`, most first, or by `name`. `--limit` shows up to 20 stations by default, and takes 1 to 1000. Without words or a flag, the search lists the stations with the most votes, or with `--order clicks` the ones started most in the last day. The directory lists only the stations its checks found working. A search that finds nothing prints `No stations found.`

A station whose codec reads `HLS`, such as `MP4 HLS`, streams [HLS](#hls-stations). gofi plays it when its segments are MP3, AAC or MPEG-TS, and refuses fragmented MP4 and encrypted segments, so when one does not play, pick another stream of it.

### Browsing the Directory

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

### Adding a Station From the Directory

```console
$ gofi radio add --from-browser 960e57c5
Added SomaFM Groove Salad (128k MP3).
$ gofi radio list
SomaFM Groove Salad (128k MP3)  ambient / chillout  MP3  128 kbps  US  https://ice6.somafm.com/groovesalad-128-mp3
```

`--from-browser` takes the ID a search showed, in place of the name and URL. The station keeps the directory's name, unless you give another after the ID, as in `gofi radio add --from-browser 960e57c5 "Groove Salad"`. It also takes the directory's country, codec, bitrate, homepage and logo, and a genre made of its first two tags. `--genre` and `--country` set your own instead. Like any `gofi radio add`, it works whether gofi runs or not, and a running gofi's Radio view shows the station at once. `a` in Browse adds a station the same way.

The ID column shows the first 8 characters of each station's ID, or more when two stations of the search share them. gofi keeps the full IDs of the last search that found stations in `$XDG_CACHE_HOME/gofi/radio-search.json`, readable by you only. The short ID refers to a station of that search. The first 4 characters are enough when only one station of the search starts with them. A station's full ID works without a search. An ID that matches no station of the last search gives `no station of the last search has that id: search again, or give the station's full id`, and one that starts several gives `several stations of the last search start with that id: give more of it`.

### What radio-browser.info Sees

gofi finds the directory's servers through DNS, tries them in random order, and names itself and its version in each request, such as `gofi/0.1.0`. Each request comes from your address.

| What you do                                   | What gofi asks                                             |
|-----------------------------------------------|------------------------------------------------------------|
| `gofi radio search`, `gofi radio browse`      | Your words and flags                                       |
| `gofi radio add --from-browser`               | The station, by its ID                                     |
| Open Browse, search, filter, sort or scroll   | The stations for your search and filters, a page at a time |
| Open Browse's tag, country or language picker | That list, the first time it opens                         |
| Start a station added from the directory      | A click, which sends the station's ID                      |
| Start a station from Browse without adding it | A click, the same way                                      |

The running gofi sends a click each time a station from the directory starts playing, as the directory asks every app to, so that popular stations rank higher. A station from the directory is one you added with `--from-browser` or Browse's `a`, one whose stream URL is the same as one of theirs, or one you played from Browse while gofi runs, whose ID gofi keeps in memory for that run only, for up to 256 stations. Playing the station anew counts as a start, while pausing and resuming it, a [reconnect](#reconnecting), or the stream gofi opens ahead for gapless playback does not.

Stations you add by their URL or import from a playlist never contact the directory, unless you also added the same stream from it. A station whose stream URL you change in [Edit station](../../usage/tui/radio/#editing-and-removing) forgets its directory ID, and its plays stop counting there. A gofi that never opens Browse and plays no station from the directory never contacts it. To keep your plays to yourself, turn the clicks off, which takes effect at once, even in a running gofi:

```bash
gofi config set radio.report_clicks false
```

## The Radio View

`6` opens the Radio view, which lists your stations, plays them, and adds, edits, removes, imports and browses for them. [Radio view](../../usage/tui/radio/) covers its keys, its dialogs and Browse.

From the shell, `gofi radio play NAME` plays a saved station in the running gofi, replacing the queue.

## Playing a Station

A station is live. The player shows `● LIVE` and how long you have listened, such as `1:12:04 listening`, in place of the progress bar, and the stream's format, such as `MP3 · 128 kbps · ICY`. The title is the song the station names in its stream, with the station's name below it. A station that sends no song titles shows its own name. When nothing follows the station in the queue, its description shows where the next track would be.

The cover shows the art the station names with the song, such as the album's cover or the station's logo. A station that names none shows its logo: the one radio-browser.info lists for a station added from there, or the one you give it with `--logo` or in Add station and Edit station. A station without either shows gofi's icon. The art shows in the desktop's media controls as album covers do.

A station cannot seek, and **Previous** is dimmed. In the queue its length reads `live`.

Pausing a station ends its connection. A paused station uses no bandwidth. Resuming connects again and plays what is on air now, and the time you have listened starts over. A station queued after a track connects as that track ends.

## HLS Stations

A station's stream URL can be an HLS playlist, as many broadcasters and radio-browser.info list them, often ending in `.m3u8`. gofi follows it as a stream:

- **Variants.** From a playlist that offers several streams, gofi picks an audio-only one with the highest bandwidth, then one whose codecs the playlist does not give, and from streams that also have video the one with the lowest bandwidth, since only its audio plays.
- **Segments.** gofi plays segments of packed MP3, packed AAC, or MPEG-TS carrying AAC. MP3 plays natively, and AAC and MPEG-TS need [ffmpeg](../../usage/playback/output/#formats-that-need-ffmpeg).
- **Refused.** A stream that encrypts its segments, or sends fragmented MP4 segments, does not play. It fails with a **Could not play** toast, and the [log](../../reference/files/#logs) says why.
- **Titles.** The song comes from the ID3 tags in the segments, or the titles in the playlist.
- **Live playlists.** gofi reloads a live playlist as the stream asks. One that gains no new segment for 4 of its target durations counts as dropped, and gofi [reconnects](#reconnecting), as it does when a reload or a segment fails. A playlist that ends, such as a finished event, plays to its end and is not reopened.

The player shows the codec and the bitrate the playlist gives, without `ICY`.

## Reconnecting

When a station's stream drops after it has started, gofi plays silence and reconnects: after 1 second, then after twice as long each time, up to 30 seconds between tries. The player shows `◐ reconnecting` meanwhile. A try that gets no audio within 10 seconds fails. When the station has not answered for 2 minutes, gofi gives up with a **Could not play** toast, and moves on to the next entry in the queue.

A station that fails to open in the first place is not retried.

## Formats

gofi plays a stream by the type the station sends. MP3, Ogg Vorbis, FLAC and WAV streams play natively. AAC, MP4, Opus and WebM streams need [ffmpeg](../../usage/playback/output/#formats-that-need-ffmpeg). [HLS stations](#hls-stations) play by their segments. A playlist link that is not HLS, such as a `.m3u` or `.pls` list of stream addresses given as the stream URL, does not play. Download the playlist and import the file with `gofi radio import`, or with [Import M3U/PLS](../../usage/tui/radio/#importing-a-playlist) in the TUI, instead.

## Scrobbling

Radio plays go to ListenBrainz only, when the station sends its songs as `Artist - Title`. See [Scrobbling](../../usage/scrobbling/#listenbrainz).
