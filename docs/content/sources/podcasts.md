---
title: Podcasts
description: Follow podcasts by their RSS or Atom feed, refresh them, play an episode where it stopped, and import or export OPML
weight: 6
---

gofi follows podcasts by their RSS or Atom feed. It keeps each podcast's episodes in its database with how far you played each one, refreshes the feeds while it runs, and reads and writes the OPML lists other podcast apps use. The `gofi podcast` commands do all of this from the shell.

## Adding a podcast

```console
$ gofi podcast add https://feeds.example.com/song-exploder.xml
Added Song Exploder, 3 episodes.
```

`gofi podcast add` fetches the feed and keeps the podcast with its episodes. The address must start with `http://` or `https://`. The podcast takes the feed's title, or the feed's host when it gives none, and its iTunes author, or else the feed's first author.

An episode is a feed item with audio: its first enclosure whose media type is `audio/`, or whose type says nothing and whose file ends in `.mp3`, `.m4a`, `.aac`, `.ogg`, `.oga`, `.opus`, `.flac` or `.wav`. Items without audio are left out. An episode without a title takes its file's name.

| Message                                        | Means                                         |
|------------------------------------------------|-----------------------------------------------|
| `that podcast is already added`                | gofi follows this feed already                |
| `the server refused the feed: HTTP 404`        | The server answered with an error             |
| `the address is not a podcast feed`            | The address answered with no RSS or Atom feed |
| `feed URL must start with http:// or https://` | The address is not a web address              |

A feed may be up to 32 MiB, and gofi gives each fetch a minute.

## Refreshing

```console
$ gofi podcast refresh
Song Exploder: 1 new episode
The Daily Mix: up to date
```

`gofi podcast refresh` fetches the feed of every podcast, or of the one you name, as in `gofi podcast refresh song exploder`. It fetches up to 4 feeds at once, and asks each server for its feed only when the feed changed since the last fetch. Each podcast's line reads `up to date`, the number of new episodes, or `could not refresh:` and the reason. When any feed fails, the command ends with `some feeds failed: 1 of 3` and exits with status 1.

A refresh adds the new episodes and updates the others, and keeps how far you played each one. An episode that has left the feed stays.

While gofi runs, it refreshes each podcast once `podcasts.refresh_hours` have passed since its last refresh, every 6 hours by default:

```bash
gofi config set podcasts.refresh_hours 24
```

The setting takes 1 to 168 hours and applies at once. A podcast that is due when gofi starts, such as one last refreshed the day before, refreshes straight away. A refresh that fails goes to the [log](/files/#logs), and gofi tries that podcast again after the same interval.

## Naming a podcast

The commands that take a podcast's name match its title, ignoring case: the title itself, else the only title that holds the words, else the feed's address. So `gofi podcast episodes song` finds Song Exploder. `episodes`, `refresh` and `remove` join the words you give, so they need no quotes. When several titles hold the words, the command lists them, as in `more than one matches: Song Exploder, Songs of Praise`, and when none does it prints `no podcast matches:` and the words.

## Listing

```console
$ gofi podcast list
Song Exploder  Hrishikesh Hirway  3 episodes  https://feeds.example.com/song-exploder.xml
$ gofi podcast episodes song exploder
1  2026-10-06  21:04    at 7:12  Björk - Atopos
2  2026-09-29  1:02:05  played   Massive Attack - Angel
3  2026-09-22  18:30    new      Portishead - Roads
```

`gofi podcast list` shows each podcast by title, with its author, its number of episodes and its feed. `gofi podcast episodes` lists a podcast's episodes, newest first, with their number, date, length, how far you played each one, and their title:

| Progress  | Means                                       |
|-----------|---------------------------------------------|
| `new`     | Not played yet                              |
| `at 7:12` | Stopped partway, at that position           |
| `played`  | Played to its end. It starts over next time |

A date or length the feed does not give shows as `-`. `--limit` lists that many episodes, 20 by default, or every one with `--limit 0`. The numbers are the ones `gofi podcast play` takes, 1 for the newest.

## Playing an episode

```console
$ gofi podcast play "song exploder"
Playing Björk - Atopos from Song Exploder at 7:12.
$ gofi podcast play "song exploder" 3
Playing Portishead - Roads from Song Exploder.
```

`gofi podcast play NAME [EPISODE]` replaces the queue with an episode in the running gofi and plays it from where it stopped. It takes the podcast's name as one argument, so quote a name of several words. EPISODE is its number in `gofi podcast episodes`, or its title or part of it. Without it, gofi plays the newest episode you stopped partway through, else the newest one you have not finished, else the newest. With no gofi running, it prints `gofi: gofi is not running`.

An episode starts where it stopped when it can open partway through: an MP3, a FLAC with a seek table or a WAV, from a host that answers byte range requests, as [server songs](/playback/seeking/#server-songs) do. Any other episode plays from its start, and so does an episode you finished.

### How far you played

While an episode plays, gofi saves its position every 10 seconds, at once when you pause it, and when playback moves on from it. An episode heard to within 30 seconds of its end, or to its last tenth when it is under 5 minutes long, counts as played, as does one the queue ran out after.

Only `gofi podcast play` starts an episode where it stopped. Played again from the queue, such as with `enter` in the [Queue view](/tui/queue/), `p` or `gofi queue jump`, an episode starts from its beginning, and gofi then saves its new position over the old one. After gofi restarts, an episode that was current comes back at the queue's saved position. When it can open partway through, `space` carries on from there. When it cannot, the first resume does nothing for it and the second plays it from its start, as for a [station](/playback/queue/#what-a-restart-keeps).

### Seeking and formats

An episode seeks as it resumes: MP3, FLAC with a seek table and WAV episodes seek, from a host that answers byte range requests, and other formats do not. gofi tells an episode's format from the media type its host sends, then the type the feed gives, then the file's extension. Episodes in AAC, M4A or Opus need [ffmpeg](/playback/output/#formats-that-need-ffmpeg), and an episode whose format gofi cannot tell fails with `unsupported episode format`.

## Podcasts in the TUI

The library views and Search do not list podcasts, so play an episode with `gofi podcast play`. Once it plays, it shows in the queue, the player and the [Now playing view](/tui/now-playing/) like a track: the title is the episode's, the artist is the podcast's author, the album is the podcast, and the year is the episode's. The source reads `Podcast`. Episodes have no cover art in the TUI.

An episode is not a music play, so gofi [scrobbles](/scrobbling/) none of them, to any service.

## OPML subscription lists

Most podcast apps export the podcasts you follow as an OPML file, and import one. gofi does both:

```console
$ gofi podcast import subscriptions.opml
Could not add Gone Show: the server refused the feed: HTTP 404
Added 12 podcasts, skipped 1 already added.
gofi: some feeds failed: 1 of 14
$ gofi podcast export podcasts.opml
Exported 13 podcasts to podcasts.opml.
```

`gofi podcast import` adds every feed of the list, from every folder of it down to 8 levels, and leaves out the feeds gofi follows already. It keeps only `http://` and `https://` feeds, each once, and fetches up to 4 at once. Each feed that fails gets a `Could not add` line, and the command then exits with status 1. gofi reads up to 8 MiB of a list. The command reads the file itself, so a relative path starts in your shell's working directory, also while gofi runs. A list that names no feed gives `the list names no podcast feeds`.

`gofi podcast export` writes an OPML 2.0 list, titled `gofi podcasts`, with one outline per podcast, to the file you name, or to standard output for `-`:

```bash
gofi podcast export -
```

## Removing a podcast

```console
$ gofi podcast remove song exploder
Removed Song Exploder.
```

Removing a podcast deletes its episodes and how far you played them. It leaves the queue as it is.

## While gofi runs

| Commands                                          | With gofi running                     | With gofi closed                   |
|---------------------------------------------------|---------------------------------------|------------------------------------|
| `gofi podcast add`, `import`, `refresh`, `remove` | The running gofi fetches and keeps it | The command does it itself         |
| `gofi podcast list`, `episodes`, `export`         | Read the database alongside it        | Read the database                  |
| `gofi podcast play`                               | Plays in the running gofi             | Prints `gofi: gofi is not running` |

gofi fetches feeds and episodes straight from their hosts, and names itself `gofi` in each request. [`gofi podcast`](/cli-reference/podcast/) lists every command and flag.
