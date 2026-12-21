---
title: Search
description: Search every source at once, or one source, from the TUI
weight: 5
---

`/` opens Search, or a click on the search box in the header. gofi asks your music folders and every server at once, and shows the results grouped by source as they arrive. `f` opens a [find](#find) instead, in one source and for one kind.

## Typing a Query

The search starts 200 milliseconds after you stop typing. `backspace` deletes the last character, and a paste adds its text. While you type, every key goes into the query, including `q`, `space` and the digits. `esc` closes Search and clears the query.

`↓`, `tab` or `enter` move from the query to the results, once there is a result to move to. `esc`, `/`, or `↑` on the first result move back to the query.

## The Results

The panel's title counts the results and the sources that answered, such as `27 results · 3 of 3 sources`. Each source has a group, Local first, then the servers by name, with the artists, albums, tracks and playlists it found. The group's header shows the source's name, its number of matches, and then its status:

| Status                  | Means                                           |
|-------------------------|-------------------------------------------------|
| `searching…`            | The source has not answered yet                 |
| `18 ms`, `1.2 s`        | How long the source took                        |
| `timed out`             | The source did not answer within 5 seconds      |
| `error:` and the reason | The source failed                               |
| `not in search`         | The source sits out of searches of every source |

A search of every source shows at most 3 artists, 5 albums, 10 tracks and 5 playlists from each source, and `see all ›` beside a group that has matches. `No results` shows once every source has answered and none matched.

## Keys in the Results

| Key                      | Does                                                                                          |
|--------------------------|-----------------------------------------------------------------------------------------------|
| `↑` `↓`, `j` `k`         | Move between results, skipping headers                                                        |
| `g` `G`, `pgup` `pgdown` | Jump to the first or last result, or by a page                                                |
| `tab`                    | Jumps to the next source's results                                                            |
| `→`                      | Shows every result of the source under the cursor                                             |
| `←`                      | Goes back to every source                                                                     |
| `[`, `]`                 | Steps the scope through every source, then each source one after another                      |
| `enter`                  | Plays a track on its own, or an album from its first track. On an artist, opens their albums  |
| `a`                      | Adds a track or an album to the queue                                                         |
| `*`                      | Marks the artist, the album or the track as a [favorite](../../playback/favorites/), or unmarks it |
| `P`                      | Opens the [Add to playlist](../library/#add-to-playlist) menu for the album or the track    |
| `1` to `7`               | Closes Search and opens that view                                                             |

A `*` before an album's or a track's title marks a favorite. `*` and `P` do nothing on a playlist.

A YouTube or SoundCloud group names each track's channel or uploader in place of its album, and its playlists' owners and counts, such as `Field Notes · 48 tracks`. A SoundCloud track that SoundCloud serves you as a preview alone, or blocks, is dimmed whole, with `preview only` or `unavailable` left of its length. The cursor never starts on one, and `enter` and `a` on it do nothing: gofi never plays a preview. A YouTube video that cannot play is dimmed the same way, with `unavailable` in place of its length.

The playback keys keep working while the results have focus: `space`, `n`, `p`, `s`, `r`, `+`, `-`, `m` and `shift+←` `shift+→`. `?` opens the help.

## One Source

`→` on a group, a click on its header, or `[` and `]` scope the search to one source, and the scope's name shows at the right of the search box. A scoped search requests up to 50 artists, albums and tracks, and its results scroll. `←` goes back to every source. Search opens in the scope you used last.

An artist you open with `enter` shows their albums in the [Albums view](../library/#albums). `esc` there brings back the search results.

## Find

`f` in the Albums, Artists, Tracks or Playlists view opens Search as a find: a search of the source you browse, for albums, artists, tracks or playlists alone, as the view lists them. The kind shows after the scope in the search box, such as `Local · albums ▾`, and `[` and `]` keep it as they change the scope. Closing Search ends the find. See [Finding in a list](../library/#finding-in-a-list).

[Search across sources](../../../sources/search/) explains which sources a search asks, how to leave one out, and how local files match.
