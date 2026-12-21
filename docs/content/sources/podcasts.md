---
title: Podcasts
description: Follow podcasts by their RSS or Atom feed, refresh them, play an episode where it stopped, and import or export OPML
weight: 6
---

gofi follows podcasts by their RSS or Atom feed. It keeps each podcast's episodes in its database with how far you played each one, refreshes the feeds while it runs, and reads and writes the OPML lists other podcast apps use. The `gofi podcast` commands do the same from the shell.

## Adding a Podcast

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

## Private Feeds

A private feed's URL contains its own credential: a token in the query string, as Patreon and Supercast feeds have, a user name and password before the host, or a token in the path, as Substack's private feeds have. gofi treats a URL with a user name or a query string as private, and `--private` marks one whose token is in its path:

```bash
gofi podcast add -
gofi podcast add - --private
```

`gofi podcast add -` asks for the URL with `Feed URL:` and does not show what you type. The URL never enters your shell history. `gofi podcast add URL` refuses a private URL with `private feed: add it with gofi podcast add -, which asks for its URL`. Add private feeds while gofi is closed. While it runs, the command prints `already running: quit it first to add a private feed`.

The full URL is kept in the [secrets store](../../reference/security/), and with no secrets store gofi refuses the feed. The database keeps the address without its credentials, or only its scheme and host for `--private`, and `gofi podcast list` shows that address. gofi saves no address of a private feed's audio or cover art. It finds each episode in a fresh fetch of the feed when the episode plays. Episodes keep their details and where you stopped, as any podcast's do.

gofi keeps the addresses a fetch found only while it runs. After a restart, a private feed's episode plays only once gofi fetches the feed again. An episode the feed no longer lists then cannot play, with `the feed no longer lists the episode`. And while the feed's host is down, none of its episodes plays until gofi can fetch the feed again.

gofi moves the private feed URLs that an earlier gofi kept in the database into the secrets store, then rewrites the database file. The backups taken before each migration, `gofi.db.v<N>-<time>.bak`, still hold them. gofi never deletes your backups, so delete the ones you don't need.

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

The setting takes 1 to 168 hours and applies at once. A podcast that is due when gofi starts, such as one last refreshed the day before, refreshes straight away. A refresh that fails goes to the [log](../../reference/files/#logs), and gofi tries that podcast again after the same interval.

## Naming a Podcast

The commands that take a podcast's name match its title, ignoring case: the title itself, else the only title that holds the words, else the feed's address. `gofi podcast episodes song` then finds Song Exploder. `episodes`, `play`, `refresh` and `remove` join the words you give, so they need no quotes. When several titles hold the words, the command lists them, as in `more than one matches: Song Exploder, Songs of Praise`, and when none does it prints `no podcast matches:` and the words.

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

## Playing an Episode

```console
$ gofi podcast play song exploder
Playing Björk - Atopos from Song Exploder at 7:12.
$ gofi podcast play song exploder --episode 3
Playing Portishead - Roads from Song Exploder.
```

`gofi podcast play NAME...` replaces the queue with an episode in the running gofi and plays it from where it stopped. Every word is part of the podcast's name, as with the other podcast commands. `--episode` (`-e`) names the episode by its number in `gofi podcast episodes`, or by its title or part of it. Without it, gofi plays the newest episode you stopped partway through, else the newest one you have not finished, else the newest. With no gofi running, it prints `gofi: gofi is not running`.

An episode starts where it stopped when it can open partway through: an MP3, a FLAC with a seek table, a WAV, a WebM or a fragmented MP4, from a host that answers byte range requests, as [server songs](../../usage/playback/seeking/#server-songs) do. Any other episode plays from its start, and so does an episode you finished.

### How Far You Played

While an episode plays, gofi saves its position every 10 seconds, at once when you pause it, and when playback moves on from it. An episode heard to within 30 seconds of its end, or to its last tenth when it is under 5 minutes long, counts as played, as does one the queue ran out after.

An episode starts where it stopped whichever way it starts: with `gofi podcast play`, with `enter` in the [Queue view](../../usage/tui/queue/) or the Up next panel, with `n`, `p` or `gofi queue jump`, with `space` after a stop, or when playback moves on to it from the entry before it. An episode you finished or never started plays from its beginning, and so does an episode you restart: `p` more than 3 seconds into it, or repeat playing it again once it ends. A seek you make while an episode opens takes it to where you sought instead.

After gofi restarts, an episode that was current comes back at the queue's saved position, and `space` carries on from there. When gofi was closed with playback stopped, the queue's saved position is the episode's start, so `space` starts the episode where it stopped instead. An episode that cannot open partway through plays from its start, as a [station](../../usage/playback/queue/#what-a-restart-keeps) does.

### Seeking and Formats

An episode seeks as it resumes: MP3, FLAC with a seek table, WAV, WebM and fragmented MP4 episodes seek, from a host that answers byte range requests, and other formats, such as a plain M4A, do not. gofi tells an episode's format from the media type its host sends, then the type the feed gives, then the file's extension. Episodes in AAC, M4A or Opus need [ffmpeg](../../usage/playback/output/#formats-that-need-ffmpeg), and an episode whose format gofi cannot tell fails with `unsupported episode format`.

## Podcasts in the TUI

The library views and Search do not list podcasts, so play an episode with `gofi podcast play`. Once it plays, it shows in the queue, the player and the [Now playing view](../../usage/tui/now-playing/) like a track: the title is the episode's, the artist is the podcast's author, the album is the podcast, and the year is the episode's. The source reads `Podcast`. Episodes have no cover art in the TUI.

An episode is not a music play, so gofi [scrobbles](../../usage/scrobbling/) none of them, to any service.

## OPML Subscription Lists

Most podcast apps export the podcasts you follow as an OPML file, and import one. gofi does both:

```console
$ gofi podcast import subscriptions.opml
Could not add Gone Show: the server refused the feed: HTTP 404
Added 12 podcasts, skipped 1 already added.
gofi: some feeds failed: 1 of 14
$ gofi podcast export podcasts.opml
Exported 13 podcasts to podcasts.opml.
```

`gofi podcast import` adds every feed of the list, from every folder of it down to 8 levels, and leaves out the feeds gofi follows already. It keeps only `http://` and `https://` feeds, each once, and fetches up to 4 at once. Each feed that fails gets a `Could not add` line, and the command then exits with status 1. gofi reads up to 8 MiB of a list. The command reads the file itself. A relative path starts in your shell's working directory, also while gofi runs. A list without a feed gives `the list names no podcast feeds`.

`gofi podcast export` writes an OPML 2.0 list, titled `gofi podcasts`, with one outline per podcast, to the file you name, readable by you only, or to standard output for `-`:

```bash
gofi podcast export -
```

The list leaves out [private feeds](#private-feeds) and counts them, as in `Left out 2 private feeds. Export with --with-credentials to write them too.` `--with-credentials` writes them with their full URLs from the secrets store. The file then contains their credentials, and protecting it is up to you. `gofi podcast import` keeps a private feed of a list in the secrets store, as `gofi podcast add -` does, and adds it only while gofi is closed.

## Removing a Podcast

```console
$ gofi podcast remove song exploder
Removed Song Exploder.
```

Removing a podcast deletes its episodes and how far you played them. It leaves the queue as it is.

## While gofi Runs

| Commands                                          | With gofi running                                                | With gofi closed                   |
|---------------------------------------------------|------------------------------------------------------------------|------------------------------------|
| `gofi podcast add`, `import`, `refresh`, `remove` | The running gofi fetches and keeps it, apart from a private feed | The command does it itself         |
| `gofi podcast list`, `episodes`, `export`         | Read the database alongside it                                   | Read the database                  |
| `gofi podcast play`                               | Plays in the running gofi                                        | Prints `gofi: gofi is not running` |

gofi fetches feeds and episodes straight from their hosts, and names itself and its version in each request, such as `gofi/0.1.0`. [`gofi podcast`](../../reference/cli-reference/podcast/) lists every command and flag.
