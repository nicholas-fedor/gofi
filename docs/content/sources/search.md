---
title: Search Across Sources
description: Which sources a search asks, how to leave one out, timeouts, and how each source matches
weight: 9
---

A search in the TUI asks your music folders and every server at once, and shows the results grouped by source as they arrive. [Search](/tui/search/) covers the view and its keys. This page covers what a search asks and how.

## Which Sources Take Part

A search of every source asks your music folders and each server that is in search. Every source starts in search. Radio stations and [podcasts](/sources/podcasts/) are never searched.

To leave a source out, press `i` on its card in the [Sources view](/sources/#the-sources-view), or from the shell:

```bash
gofi source search plex off
gofi source search local off
gofi source search local on
```

`local` stands for your music folders, and sets the `search.local` setting. The command prints `plex: not in search` or `plex: in search`, works whether gofi runs or not, and takes effect from the next search.

A source that sits out still shows in the results as `not in search`, and you can still search it alone: `[` and `]` step through every source, in search or not.

## Timeouts and Failures

Each source has 5 seconds to answer. A source that takes longer reads `timed out`, and a source that fails reads `error:` with the reason, without holding up the others. A server whose search fails is marked offline until it next answers, and one that refuses its credentials is marked as needing a sign-in. A timeout leaves the server's status as it was, since a slow server may still be up.

A search of every source asks each source for up to 10 matches of each kind, and shows up to 3 artists, 5 albums, 10 tracks and 5 playlists from each. A search of one source asks for up to 50 of each.

## How Sources Match

| Source              | Matches                                                                                                                           |
|---------------------|-----------------------------------------------------------------------------------------------------------------------------------|
| Local               | Every word of the query against the start of a word in the title, artist, album, album artist or genre, ignoring case and accents |
| Navidrome, Subsonic | The server's own search                                                                                                           |
| Jellyfin            | The server's own search of album artists, albums and tracks                                                                       |
| Plex                | The server's own search                                                                                                           |
| YouTube             | YouTube's search of videos and playlists                                                                                          |
| SoundCloud          | SoundCloud's search of tracks and playlists                                                                                       |

So `mass ang` finds Angel by Massive Attack in your music folders, and `bjork` finds Björk. For Chinese, Japanese and Korean, a local search matches the text anywhere in those fields. What a server matches is up to the server.

A [find](/tui/library/#finding-in-a-list) on `f` wants one kind of match: albums, artists, tracks or playlists. It asks your music folders, Navidrome and Subsonic servers, Jellyfin, YouTube and SoundCloud for that kind alone, and keeps only that kind from a Plex server's answer. YouTube and SoundCloud have no artists or albums, so a find of those finds nothing there.

## From the Shell

`gofi local search` searches your music folders only:

```bash
gofi local search massive angel
```

There is no command that searches the servers.
