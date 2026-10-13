---
title: Library views
description: Albums as a list or a grid, the album detail, Artists, Tracks, Playlists and the playlist detail, and the source and sort menus
weight: 2
---

The library views browse one source at a time: your music folders, one of your servers, YouTube, or gofi's own playlists. Each shows the source it browses in its top border. The Albums, Artists and Tracks views share one source, and the Playlists view keeps its own, so switching one leaves the other as it was.

## Choosing the source

| Key      | Does                                                    |
|----------|---------------------------------------------------------|
| `ctrl+s` | Opens the source menu                                   |
| `[`, `]` | Switches to the previous or next source, wrapping round |
| `ctrl+r` | Refreshes the source, reloading what the view shows     |

These work in the Albums, Artists, Tracks and Playlists views. The album detail takes `[`, `]` and `ctrl+r`, but not `ctrl+s`, and so does the playlist detail. In the Albums, Artists and Tracks views, the source menu lists Local first, then your servers by name, each with a mark and its album count once known. It leaves out YouTube, which keeps playlists and no albums, and `[` and `]` pass over it. The Playlists view's menu is [its own](#playlists). Each source shows a mark:

| Mark | Means                                            |
|------|--------------------------------------------------|
| `●`  | Connected, or dim when not checked yet           |
| `▲`  | `sign in`: the server needs you to sign in again |
| `×`  | `offline`: the server did not answer             |

`↑` `↓` or `j` `k` move in the menu, `enter` switches to the source, and `esc` or `ctrl+s` closes it. In the Albums view, `ctrl+o` switches from it to the sort menu. A click on the source picker in the panel's border opens the menu too.

Servers are browsed live: gofi asks the server for each page as you scroll, and keeps what it fetched for up to 10 minutes. `ctrl+r` drops that and asks again, which is also how you retry a listing that failed.

In the full layout, the sidebar lists the sources under **SOURCES** too. A click on one, or `enter` on it once `tab` has moved the [focus](/tui/keys/#panel-focus) to the sidebar, browses it. A click on YouTube opens the Playlists view on it. While the Playlists view shows, a click on a server lists its playlists, and a click on Local opens the Albums view.

## Finding in a list

`f` opens a find: a [search](/tui/search/) of the source you browse alone, for the kind of thing the view lists. It works in these views:

| View                    | Finds     |
|-------------------------|-----------|
| Albums and album detail | Albums    |
| Artists                 | Artists   |
| Tracks                  | Tracks    |
| Playlists               | Playlists |

gofi's own playlists have no find, since no search reaches them.

The search box shows the source and the kind at its right, such as `Local · albums ▾`. Type the query, and the results show as they do for a search of one source, up to 50 of them. `enter` and `a` act on them as in Search.

In the results, `[` and `]` step the find through every source at once and then each source in turn, and `←` widens it to every source. The find keeps asking for the same kind. `esc` in the query closes it, and the next `/` searches for everything again, in the scope you used before the find.

## Albums

`2` opens Albums, the view gofi starts in. The panel's title has the number of albums, such as `1,046`, or `500+` while more may follow, and its bottom border shows which rows are in view, such as `1–13 of 1,046`.

### List and grid

`v` switches between a list and a grid of covers, and the border's **List** and **Grid** buttons do the same. The cursor stays on the same album. The choice lasts until gofi quits.

The list has the columns **Album**, **Artist**, **Year** and **Length**, and in a wide panel **Trk**, the number of tracks. In the widest layouts it adds **Genre** and **Added**, which reads `just now`, `3 h ago`, `yesterday`, `2 wk ago` and so on. A `▶` marks the album that is playing.

The grid shows each album as its cover with the title, artist and year below. Covers draw only in the full layout, so in the compact layout the grid shows a placeholder in their place. `←` `→` (or `h` `l`) move from album to album, `↑` `↓` (or `k` `j`) keep the column, and `g` `G` go to the first and last album. In the grid the arrows move rather than seek, and `shift+←` `shift+→` still seek.

### Keys

| Key      | Does                                                                           |
|----------|--------------------------------------------------------------------------------|
| `enter`  | Opens the album's detail view                                                  |
| `a`, `A` | Adds the whole album to the end of the queue                                   |
| `ctrl+o` | Opens the sort menu                                                            |
| `v`      | Switches between the list and the grid                                         |
| `esc`    | Leaves an artist's albums, back to every album or to the search they came from |

### Sorting

`ctrl+o` opens the sort menu. Every source offers **Recently added**, **Name**, **Artist** and **Year**, and the servers also offer **Most played** and **Random**:

| Order          | Lists                                                             |
|----------------|-------------------------------------------------------------------|
| Recently added | Newest first. The default                                         |
| Name           | A to Z                                                            |
| Artist         | By album artist, then title                                       |
| Year           | Oldest first                                                      |
| Most played    | By the server's play counts                                       |
| Random         | One shuffled sample of up to 100 albums. `ctrl+r` draws a new one |

An artist's albums, opened from a search, have their own order, **Year** by default. Both choices last until gofi quits. When you switch to a source without the chosen order, the list falls back to Recently added, and the order comes back on a source that has it.

### Loading

| Row                                | Means                                            |
|------------------------------------|--------------------------------------------------|
| `◐ loading albums from Navidrome…` | The first page is on its way                     |
| `…`                                | Rows that are still loading                      |
| `× load failed · ctrl+r`           | A page did not load. Press `ctrl+r` to try again |
| `No albums yet`                    | The source has no albums                         |

## Album detail

`enter` on an album, or a double-click, opens its detail view, with the cover, the title, the artist, a line with the year, genre, number of tracks and length, and the format the tracks share, such as the codec, bit depth and sample rate. Below are the **▶ Play**, **⇄ Shuffle** and **+ Add to queue** buttons, which work with the mouse, and the track list with its numbers, such as `2-6` for disc 2, track 6. On an album where a disc holds ten tracks or more, the numbers are padded to the same width, as in `1-01` to `1-12`, then `2-01`. An album of one disc keeps its numbers as they are.

| Key      | Does                                                                 |
|----------|----------------------------------------------------------------------|
| `enter`  | Plays the album from the track under the cursor, replacing the queue |
| `a`      | Adds the track under the cursor to the queue                         |
| `A`      | Adds the whole album to the queue                                    |
| `esc`    | Goes back to the albums                                              |
| `ctrl+r` | Reloads the tracks                                                   |

**⇄ Shuffle** turns shuffle on and plays the album.

## Artists

`1` opens Artists, with three columns side by side: **Artists**, the albums of the artist under the cursor, and the tracks of the album under the cursor. Moving the cursor in one column fills the next.

| Key      | Does                                                                                                    |
|----------|---------------------------------------------------------------------------------------------------------|
| `←`, `→` | Moves to the column on the left or right. In this view the arrows never seek                            |
| `esc`    | Moves to the column on the left                                                                         |
| `enter`  | On an artist, moves to their albums. On an album, plays it. On a track, plays its album from that track |
| `a`      | Adds every album of the artist, the album, or the track under the cursor                                |
| `A`      | Adds every album of the artist, the album, or the album of the track under the cursor                   |

A source that cannot list its artists shows `no artist list`.

## Tracks

`3` opens Tracks, every track of the source with its **Title**, **Artist**, **Album** and **Length**. Local tracks are listed by artist, then album, disc and track number. A server lists them in its own order. A Subsonic server without OpenSubsonic support lists no tracks, and the view says `no track listing on` and the server's name.

| Key     | Does                                                                                       |
|---------|--------------------------------------------------------------------------------------------|
| `enter` | Plays the track under the cursor, followed by the loaded tracks after it, up to 100 in all |
| `a`     | Adds the track to the queue                                                                |
| `A`     | Adds the track's album to the queue                                                        |

After you switch source or refresh, the first key only lists the new tracks, so `enter` never plays from a list you have not seen.

## Playlists

`7` opens Playlists, the playlists of one source: gofi's own [playlists](/playback/playlists/), a Navidrome, Subsonic, Jellyfin or Plex server's, or a YouTube account's. The first time it opens, it shows gofi's own. The panel's title counts them, such as `Playlists 14`, and its bottom border shows which rows are in view.

The list has the columns **Playlist**, **Owner**, **Tracks** and **Length**, with **Videos** in place of **Tracks** for YouTube. A playlist whose count or length the source does not give leaves that cell blank. A `▶` marks the server or YouTube playlist that is playing. The grid, on `v` or the **Grid** button, shows each playlist's cover with its count below, such as `412 videos`. The sort picker reads **Recently added**: playlists list in the order their source keeps them, gofi's by name, and have no sort menu.

The source menu, `ctrl+s` or a click on the source picker, lists gofi first, then your servers by name, then YouTube, each with its playlist count once listed. Local keeps no playlists and is left out. `[` and `]` step through the same list.

| Key      | Does                                               |
|----------|----------------------------------------------------|
| `enter`  | Opens the playlist's detail view                   |
| `a`, `A` | Adds the playlist's tracks to the end of the queue |
| `f`      | Finds playlists in the source, except gofi's own   |
| `v`      | Switches between the list and the grid             |
| `ctrl+r` | Lists the source's playlists again                 |

| Row                                   | Means                                            |
|---------------------------------------|--------------------------------------------------|
| `◐ loading playlists from Navidrome…` | The first page is on its way                     |
| `× load failed · ctrl+r`              | A page did not load. Press `ctrl+r` to try again |
| `No playlists yet`                    | The source has no playlists                      |

A server's or YouTube's playlists are read live and read-only. gofi's own change with [`gofi playlist`](/playback/playlists/#managing-playlists), and the view lists them again as each command, run while gofi runs, changes them.

## Playlist detail

`enter` on a playlist opens its detail, with its cover, its name, its owner, its count and its length in hours and minutes, such as `412 videos  ·  27 h 48 min`, the **▶ Play**, **⇄ Shuffle** and **+ Add to queue** buttons, and its tracks with their artists, or a YouTube playlist's videos with their channels. The header reads `gofi › Playlists ›` and the playlist's name, and the bottom border the range in view, such as `1–15 of 412`.

| Key      | Does                                                                    |
|----------|-------------------------------------------------------------------------|
| `enter`  | Plays the playlist from the track under the cursor, replacing the queue |
| `a`      | Adds the track under the cursor to the queue                            |
| `A`      | Adds the whole playlist to the queue                                    |
| `esc`    | Goes back to the playlists                                              |
| `ctrl+r` | Reloads the tracks                                                      |

A server's or YouTube's track queued from a playlist names the playlist as its album, so the player shows the playlist's cover and the list marks it as playing.

One of gofi's own playlists lists every entry with a **Source** column, such as `Local` or `Navidrome`. An entry that cannot play is dimmed, and its source reads why: `source removed` when gofi no longer has its source, or `missing` when the source no longer holds it. Playing the playlist leaves those out: `enter` plays the entries that can play from the one under the cursor, or from the first after it that can, and `a` on a dimmed entry adds nothing. Each entry keeps its own album, so none of gofi's playlists shows the playing marker. A playlist renamed while its detail shows takes its new name, and one deleted closes its detail.
