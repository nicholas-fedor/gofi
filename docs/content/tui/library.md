---
title: Library Views
description: Albums as a list or a grid, the album detail, Artists, Tracks, Playlists and the playlist detail, Favorites, Recently played, the Add to playlist menu, and the source and sort menus
weight: 2
---

The library views browse one source at a time: your music folders, one of your servers, YouTube, SoundCloud, or gofi's own playlists. Each shows the source it browses in its top border. The Albums, Artists and Tracks views share one source, and the Playlists view keeps its own, so switching one leaves the other as it was.

## Choosing the Source

| Key      | Does                                                    |
|----------|---------------------------------------------------------|
| `ctrl+s` | Opens the source menu                                   |
| `[`, `]` | Switches to the previous or next source, wrapping round |
| `ctrl+r` | Refreshes the source, reloading what the view shows     |

These work in the Albums, Artists, Tracks and Playlists views. The album detail takes `[`, `]` and `ctrl+r`, but not `ctrl+s`, and so does the playlist detail. In the Albums, Artists and Tracks views, the source menu lists Local first, then your servers by name, each with a mark and its album count once known. It leaves out YouTube and SoundCloud, which keep playlists and no albums, and `[` and `]` pass over them. The Playlists view's menu is [its own](#playlists). Each source shows a mark:

| Mark | Means                                            |
|------|--------------------------------------------------|
| `●`  | Connected, or dim when not checked yet           |
| `▲`  | `sign in`: the server needs you to sign in again |
| `×`  | `offline`: the server did not answer             |

`↑` `↓` or `j` `k` move in the menu, `enter` switches to the source, and `esc` or `ctrl+s` closes it. In the Albums view, `ctrl+o` switches from it to the sort menu. A click on the source picker in the panel's border opens the menu too.

A server's albums, artists and tracks list from the copy gofi keeps of them, which it checks against the server as it starts and every 15 minutes. `ctrl+r` copies the lists again whatever the server says. That is how you pick up a track you retagged right away, since a change that leaves its album as it was is not noticed on its own. `ctrl+r` is also how you retry a listing that failed. When a new copy or a scan of your music folders changes a list you have open, the list updates in place and the cursor stays on its row.

In the full layout, the sidebar lists the sources under **SOURCES** too, each with [a count that follows the open view](../#sidebar-counts). A click on one, or `enter` on it once `tab` has moved the [focus](../keys/#panel-focus) to the sidebar, browses it. A click on YouTube or SoundCloud opens the Playlists view on it. While the Playlists view shows, a click on a server lists its playlists, and a click on Local opens the Albums view.

## Finding in a List

`f` opens a find: a [search](../search/) of the source you browse alone, for the kind of thing the view lists. It works in these views:

| View                    | Finds     |
|-------------------------|-----------|
| Albums and album detail | Albums    |
| Artists                 | Artists   |
| Tracks                  | Tracks    |
| Playlists               | Playlists |

gofi's own playlists have no find, since a search does not ask them.

The search box shows the source and the kind at its right, such as `Local · albums ▾`. Type the query, and the results show as they do for a search of one source, up to 50 of them. `enter` and `a` act on them as in Search.

In the results, `[` and `]` step the find through every source at once and then each source one after another, and `←` widens it to every source. The find keeps asking for the same kind. `esc` in the query closes it, and the next `/` searches for everything again, in the scope you used before the find.

## Albums

`2` opens Albums, the view gofi starts in. The panel's title has the number of albums, such as `1,046`, or `500+` while more may follow, and its bottom border shows which rows are in view, such as `1–13 of 1,046`.

### List and Grid

`v` switches between a list and a grid of covers, and the border's **List** and **Grid** buttons do the same. The cursor stays on the same album. The choice lasts until gofi quits.

The list has the columns **Album**, **Artist**, **Year** and **Length**, and in a wide panel **Trk**, the number of tracks. In the widest layouts it adds **Genre** and **Added**, which reads `just now`, `3 h ago`, `yesterday`, `2 wk ago` and so on. A `▶` marks the album that is playing, and a `*` in the same place marks a [favorite](../../playback/favorites/), except on the album that is playing.

The grid shows each album as its cover with the title, artist and year below. `←` `→` (or `h` `l`) move from album to album, `↑` `↓` (or `k` `j`) keep the column, and `g` `G` go to the first and last album. In the grid the arrows move rather than seek, and `shift+←` `shift+→` still seek.

### Keys

| Key      | Does                                                                           |
|----------|--------------------------------------------------------------------------------|
| `enter`  | Opens the album's detail view                                                  |
| `a`, `A` | Adds the whole album to the end of the queue                                   |
| `*`      | Marks the album as a favorite, or unmarks it                                   |
| `P`      | Opens the [Add to playlist](#add-to-playlist) menu for the album               |
| `ctrl+o` | Opens the sort menu                                                            |
| `v`      | Switches between the list and the grid                                         |
| `esc`    | Leaves an artist's albums, back to every album or to the search they came from |

### Sorting

`ctrl+o` opens the sort menu. Your music folders and the music servers offer **Recently added**, **Name**, **Artist**, **Year**, **Most played**, **Genre**, **Tracks** and **Length**. The servers also offer **Random**. A server offers Genre, Tracks and Length once gofi's first copy of its lists is finished. SoundCloud lists albums by **Recently added** alone:

| Order          | Lists                                                               |
|----------------|---------------------------------------------------------------------|
| Recently added | Newest first. The default                                           |
| Name           | A to Z                                                              |
| Artist         | By album artist, then title                                         |
| Year           | Oldest first                                                        |
| Most played    | By the server's play counts, or by gofi's own in your music folders |
| Random         | One shuffled sample of up to 100 albums. `ctrl+r` draws a new one   |
| Genre          | By genre, A to Z, then by album artist and title                    |
| Tracks         | The albums with the most tracks first                               |
| Length         | The longest albums first                                            |

Choosing the order in use again runs it the other way: oldest first, Z to A, or the newest year first. A click on the title of the column the list is ordered by does the same, and a click on another column's title orders the list by it. That column's title shows an arrow, `↑` while its lowest value comes first and `↓` while its highest does, such as `Year↑` or `↓Added`. On a source that offers those orders, the **Genre**, **Trk** and **Length** columns order the list too. Your music folders run every order both ways. A server does too once gofi's first copy of its lists is finished, apart from Random, and apart from Most played on Navidrome and other Subsonic servers. Until then, Jellyfin and Plex run every order but Random both ways. Navidrome and other Subsonic servers run Year both ways. A Plex server runs each music library the other way and keeps the libraries in their order. Albums without a title, an artist, a year, a genre or a known length come last in the order that sorts by it, whichever way it runs. That holds in your music folders, in gofi's copy of a server's lists, and where a server keeps them last.

In your music folders, a name sorts under the file's sort tag where it has one: TITLESORT, ARTISTSORT, ALBUMSORT or ALBUMARTISTSORT, or the ID3 frames that hold them. A name without one sorts without a leading article. The Beatles then sorts under B. The articles are The, El, La, Los, Las, Le, Les, Os, As, O and A by default, and **Sort without** in [Settings › Library](../settings/#library) changes them. gofi reads no sort tags from M4A files. Their names follow the article rule. gofi's copy of a server's lists sorts an album or a track under the title the server sorts it by, where the server sends one, such as Navidrome's sort name. Other names there sort without a leading article. Artists and tracks sort their names the same way.

An artist's albums, opened from a search, have their own order, **Year** by default. Both choices last until gofi quits. When you switch to a source without the chosen order, the list falls back to Recently added, and the order comes back on a source that has it.

While gofi keeps favorites, the panel's top border shows `☆ favorites` after the sort picker. `F` or a click on it lists the source's favorite albums alone, each with its track count and length as the source gives its tracks. The star then fills and turns the accent colour, `★ favorites`, and the panel's title and its bottom border count the favorites. They list in the order in use, where Recently added means the newest favorite first. `F` again lists every album. An artist's albums offer no favorites toggle. At 80 columns the toggle shows its star alone.

### Browsing by Genre or Decade

Below a rule, the menu offers **Genre…** and **Decade…** on a source that can list its albums that way: the local files, Navidrome and other Subsonic servers, Jellyfin, and Plex. YouTube and SoundCloud list their albums in their orders alone. Genre… asks the source for its genres and shows them in the sort menu's place, with **Any genre** first. Decade… does the same with the decades the source's albums come from, newest first, such as `1990s`. Choosing one lists the albums of that genre or decade in the order chosen, and the breadcrumb ends with it, such as `gofi › Albums › Trip hop`. `esc` lists every album again, and Any does the same from the menu.

One filter applies at a time: a genre, a decade or an artist's albums replaces the one before, and the favorites toggle lists every favorite album again. In the local files an album takes one genre, the last in name order among its tracks' genres, and the year of its latest track. A Subsonic server lists a genre's or a decade's albums in its own order, whatever the sort menu chose. It lists no years. Its decade menu runs from this decade back to the 1950s, and a decade without albums lists none. Jellyfin and Plex list a genre's or a decade's albums in the order chosen. For Genre, Tracks and Length, which those servers do not sort by, gofi reads that genre's or decade's albums and sorts them itself. A Plex server lists the genres Plex gives its albums, which can be fewer than its tracks have. It lists a genre's or a decade's albums one music library after another, as it lists every album.

### Loading

| Row                                | Means                                            |
|------------------------------------|--------------------------------------------------|
| `◐ loading albums from Navidrome…` | The first page is loading                        |
| Grey bars                          | Rows that are still loading                      |
| `× load failed · ctrl+r`           | A page did not load. Press `ctrl+r` to try again |
| `No albums yet`                    | The source has no albums                         |

A row that is still loading shows grey bars where its values will show, and a lighter band moves across the bars while they wait. With **Motion** off in **Settings › Advanced** (`ui.motion`), the bars do not move.

Every list loads the rows on screen as you scroll. The local files read each page straight from the index, and a server's albums, artists and tracks read it from gofi's copy of the server's lists. gofi asks the server itself, in pages of 500, for what the copy does not hold. That is every list until the first copy is finished, the albums of a genre or a decade, the orders by plays and at random, and playlists. It keeps those answers for up to 10 minutes.

## Album Detail

`enter` on an album, or a double-click, opens its detail view, with the cover, the title, the artist, a line with the year, genre, number of tracks and length, and the format the tracks share, such as the codec, bit depth and sample rate. A click on the artist opens the artist's albums, where the source lists artists. Below are the **▶ Play**, **⇄ Shuffle** and **+ Add to queue** buttons, which work with the mouse, and the track list with its numbers, such as `2-6` for disc 2, track 6. On an album where a disc has ten tracks or more, the numbers are padded to the same width, as in `1-01` to `1-12`, then `2-01`. An album of one disc keeps its numbers as they are.

| Key      | Does                                                                 |
|----------|----------------------------------------------------------------------|
| `enter`  | Plays the album from the track under the cursor, replacing the queue |
| `a`      | Adds the track under the cursor to the queue                         |
| `A`      | Adds the whole album to the queue                                    |
| `*`      | Marks the track under the cursor as a favorite, or unmarks it        |
| `P`      | Opens the [Add to playlist](#add-to-playlist) menu for the track     |
| `esc`    | Goes back to the albums                                              |
| `ctrl+r` | Reloads the tracks                                                   |

**⇄ Shuffle** turns shuffle on and plays the album. A favorite album's title is followed by a `*`, and so is each favorite track's number, in the place of the `▶` of the track playing.

## Artists

`1` opens Artists, with three columns side by side: **Artists**, the albums of the artist under the cursor, and the tracks of the album under the cursor. Moving the cursor in one column fills the next.

| Key      | Does                                                                                                    |
|----------|---------------------------------------------------------------------------------------------------------|
| `←`, `→` | Moves to the column on the left or right. In this view the arrows never seek                            |
| `esc`    | Moves to the column on the left                                                                         |
| `enter`  | On an artist, moves to their albums. On an album, plays it. On a track, plays its album from that track |
| `a`      | Adds every album of the artist, the album, or the track under the cursor                                |
| `A`      | Adds every album of the artist, the album, or the album of the track under the cursor                   |
| `*`      | Marks the artist, the album or the track under the cursor as a favorite, or unmarks it                  |
| `P`      | Opens the [Add to playlist](#add-to-playlist) menu for the album or the track                           |

Each column marks its favorites with a `*` at its left edge. A source that cannot list its artists shows `no artist list`.

### Sorting Artists

`ctrl+o`, or a click on the sort picker, opens the sort menu with the orders the source offers:

| Order          | Lists                                    | Offered by                               |
|----------------|------------------------------------------|------------------------------------------|
| Name           | By name, A to Z                          | Every source                             |
| Albums         | The artists with the most albums first   | Your music folders and the music servers |
| Recently added | The artists with the newest albums first | Your music folders and the music servers |

A server offers all three once gofi's first copy of its lists is finished. Until then, Navidrome and other Subsonic servers offer Name and Albums, and Jellyfin and Plex offer Name and Recently added.

Choosing the order in use again runs it the other way. While the artists list by name, the **Artists** column's title shows an arrow, `Artists↑` from A to Z and `Artists↓` from Z to A, and a click on it does the same. A source without the chosen order lists by name, and the choice lasts until gofi quits. Until the first copy is finished, a Subsonic server sorts by its own name order, which skips a leading The, and runs it the other way.

An artist's albums join the queue one at a time, each as soon as its tracks load, and the panel's top border reads `◐ adding 2 of 5 albums` meanwhile. Switching the source, refreshing it, or adding another artist stops the add and keeps the albums already added, and a toast says how many joined. An album that fails to load stops the add the same way.

## Tracks

`3` opens Tracks, every track of the source with its **Title**, **Artist**, **Album** and **Length**. Tracks are listed by artist, then album, disc and track number. A Subsonic server without OpenSubsonic support lists no tracks, and the view says `no track listing on` and the server's name.

| Key     | Does                                                                                       |
|---------|--------------------------------------------------------------------------------------------|
| `enter` | Plays the track under the cursor, followed by the loaded tracks after it, up to 100 in all |
| `a`     | Adds the track to the queue                                                                |
| `A`     | Adds the track's album to the queue                                                        |
| `*`     | Marks the track as a favorite, or unmarks it                                               |
| `P`     | Opens the [Add to playlist](#add-to-playlist) menu for the track                           |

A `*` marks each favorite where the `▶` of the track playing shows.

### Sorting Tracks

`ctrl+o`, or a click on the sort picker, opens the sort menu. Your music folders, Jellyfin and Plex offer every order. So do Navidrome and other Subsonic servers once gofi's first copy of their tracks is finished, and they list by artist alone until then:

| Order          | Lists                                                                        |
|----------------|------------------------------------------------------------------------------|
| Artist         | By artist, then album, disc and track number                                 |
| Title          | By title, A to Z                                                             |
| Album          | By album, A to Z, each album's tracks by disc and number                     |
| Recently added | The newest first, by when a file last changed or when a server added a track |
| Length         | The shortest first                                                           |

Choosing the order in use again runs it the other way, and so does a click on the title of the column the list is ordered by. A click on another column's title orders the list by it. That column's title shows an arrow, `↑` while its lowest value comes first and `↓` while its highest does, such as `Artist↑`. In your music folders and in gofi's copy of a server's lists, tracks without what the order sorts by come last, whichever way it runs. Until the first copy is finished, a Plex server sorts each music library and keeps the libraries in their order. The choice lasts until gofi quits, and a source without the chosen order lists by artist.

While gofi keeps favorites, the panel's top border shows `☆ favorites` after the sort picker. `F` or a click on it lists the source's favorite tracks alone, in the order in use, and counts them. The star then reads `★ favorites`, and `F` again lists every track.

After you switch source or refresh, the first key only lists the new tracks, so `enter` never plays from a list you have not seen.

## Playlists

`4` opens Playlists, the playlists of one source: gofi's own lists, a Navidrome, Subsonic, Jellyfin or Plex server's, or a YouTube or SoundCloud account's. The first time it opens, it shows gofi's own: [Favorites](#favorites) and [Recently played](#recently-played) first, then your own [playlists](../../playback/playlists/), then `+ New playlist`. The panel's title counts them, such as `Playlists 14`, and its bottom border shows which rows are in view. Neither counts `+ New playlist`.

The list has the columns **Playlist**, **Owner**, **Tracks** and **Length**, with **Videos** in place of **Tracks** for YouTube. A playlist whose count or length the source does not give leaves that cell blank. Favorites counts its favorite tracks and their length, and Recently played its plays. A `▶` marks the playlist that is playing. A server's playlist that you cannot change has a mark after its name, in dim text. A Plex smart playlist reads `smart`, since Plex fills it by its rules. A playlist another user owns, or a Navidrome smart playlist, reads `read-only`. The grid, on `v` or the **Grid** button, shows each playlist's cover with its count below, such as `412 videos`, or its mark in place of the count. `ctrl+o`, or a click on the sort picker, opens the sort menu. It offers only the orders the open source can list in, and its first entry is the default:

| Source                                         | Orders                                              |
|------------------------------------------------|-----------------------------------------------------|
| gofi, Navidrome, Subsonic, Plex and SoundCloud | Recently added, Name, Recently changed, Tracks      |
| Jellyfin                                       | Recently added, Name, Tracks                        |
| YouTube, signed in with Google                 | Source order, Name, Videos                          |
| YouTube, with browser cookies only             | Source order, Name                                  |

Recently added and Recently changed list the newest first, and Tracks and Videos list the playlists that have the most first. **Source order** is the order the source keeps its playlists in. Some lists come first in every order:

- gofi's own: Favorites and Recently played
- YouTube: Liked Music, Liked Videos, Watch later and History
- SoundCloud: Likes and Reposts

Choosing the order in use again runs it the other way: the oldest first, Z to A, the least recently changed first, or the fewest tracks first. Source order runs one way only. While the playlists list by name, the **Playlist** column's title shows an arrow, `Playlist↑` from A to Z, and while they list by count, the **Tracks** or **Videos** title does, `↓Tracks` for the most first. A click on either title sorts by it, or runs that order the other way. The lists above come first whichever way an order runs, and playlists a source gives no date for come last in Recently added and Recently changed.

The choice lasts until gofi quits. When you switch to a source without the chosen order, the list falls back to that source's first order, and the order comes back on a source that has it.

The source menu, `ctrl+s` or a click on the source picker, lists gofi first, then your servers by name, then YouTube and SoundCloud by name, each with its playlist count once listed. A SoundCloud account lists Likes, Reposts, then its playlists, and Reposts leaves its count and length blank, since SoundCloud does not say how many tracks it holds. Local keeps no playlists and is left out. `[` and `]` step through the same list.

| Key      | Does                                                                                   |
|----------|----------------------------------------------------------------------------------------|
| `enter`  | Opens the playlist's detail view, or on `+ New playlist` the New playlist dialog       |
| `a`, `A` | Adds the playlist's tracks to the end of the queue                                     |
| `n`      | Opens the New playlist dialog, on gofi's own lists                                     |
| `e`      | Opens the Rename playlist dialog of the playlist under the cursor, on gofi's own lists |
| `x`      | Asks before it deletes the playlist under the cursor, on gofi's own lists              |
| `f`      | Finds playlists in the source, except gofi's own                                       |
| `v`      | Switches between the list and the grid                                                 |
| `ctrl+r` | Lists the source's playlists again                                                     |
| `ctrl+o` | Opens the sort menu                                                                    |

| Row                                   | Means                                              |
|---------------------------------------|----------------------------------------------------|
| `◐ loading playlists from Navidrome…` | The first page is loading                          |
| `× load failed · ctrl+r`              | A page did not load. Press `ctrl+r` to try again   |
| `No playlists yet`                    | The server, YouTube or SoundCloud has no playlists |

A server's, YouTube's or SoundCloud's playlists are read live. You change a server's playlists from the list and from a playlist's detail, as the server allows, and YouTube's and SoundCloud's are read-only. A server's list ends with **+ New playlist** too, and `n`, `e` and `x` create, rename and delete its playlists, as they do gofi's own. gofi's own change in the view, and with [`gofi playlist`](../../playback/playlists/#managing-playlists), and the view lists them again as each command, run while gofi runs, changes them. New playlist and Rename playlist ask for the name in one field, with Cancel and **Create** or **Save**, and say when another playlist has that name. Deleting asks first, with the playlist's track count and length, and `y` or **Delete** deletes it. Favorites and Recently played keep their names and are never deleted.

## Playlist Detail

`enter` on a playlist opens its detail, with its cover, its name, its owner, its count and its length in hours and minutes, such as `412 videos  ·  27 h 48 min`, and its mark after them, as in `88 tracks  ·  5 h 56 min  ·  read-only`, the **▶ Play**, **⇄ Shuffle** and **+ Add to queue** buttons, and its tracks with their artists, or a YouTube playlist's videos with their channels. The header reads `gofi › Playlists ›` and the playlist's name, and the bottom border the range in view, such as `1–15 of 412`.

| Key      | Does                                                                    |
|----------|-------------------------------------------------------------------------|
| `enter`  | Plays the playlist from the track under the cursor, replacing the queue |
| `a`      | Adds the track under the cursor to the queue                            |
| `A`      | Adds the whole playlist to the queue                                    |
| `esc`    | Goes back to the playlists                                              |
| `ctrl+r` | Reloads the tracks                                                      |

A track queued from a playlist still shows the album it is on. The player shows the track's cover, and names the playlist as where it was queued from, so the list and the detail mark the playlist and the track as playing. The `*` of a favorite track shows where the `▶` does, except on the track playing, and `*` and `P` act on the track under the cursor as they do in the album detail.

A SoundCloud playlist's track that SoundCloud serves you as a preview alone, or blocks, is dimmed with `preview only` or `unavailable` in place of its artist, as a YouTube playlist's video that cannot play reads `unavailable` in place of its channel. Playing the playlist leaves those out, and `enter` and `a` on one do nothing.

One of gofi's own playlists lists every entry with a **Source** column, such as `Local` or `Navidrome`. An entry that cannot play is dimmed, and its source reads why: `source removed` when gofi no longer has its source, or `missing` when the source no longer has it. Playing the playlist leaves those out: `enter` plays the entries that can play from the one under the cursor, or from the first after it that can, and `a` on a dimmed entry adds nothing. A playlist renamed while its detail shows takes its new name, and one deleted closes its detail. Its key line reads `e rename · x remove · J/K move · X delete · esc back`:

| Key      | Does                                                |
|----------|-----------------------------------------------------|
| `e`      | Opens the Rename playlist dialog                    |
| `x`      | Removes the entry under the cursor at once          |
| `J`, `K` | Moves the entry under the cursor down or up         |
| `X`      | Asks before it deletes the playlist, then closes it |

A server's playlist that you can change takes the same keys, and gofi asks the server to make each change. A Navidrome or other Subsonic playlist changes for its owner. A Jellyfin playlist changes for its owner and for anyone it is shared with to edit, and Jellyfin refuses anyone else with a toast. A Plex playlist is always your own. A smart playlist keeps the tracks its rules give it. Its key line reads `e rename · X delete · esc back`. A `read-only` playlist takes no edit. When a track is in a Jellyfin playlist more than once, Jellyfin removes every copy, as its own apps do, and moves only the first.

## Favorites

Favorites, the first of gofi's own lists, lists every [favorite](../../playback/favorites/), newest first. **☆ Favorites** in the full layout's sidebar opens it from any view, with gofi's own lists in the Playlists view, and stays selected while it shows. It holds tracks, albums, artists and stations, each with its kind's icon in the `#` column, `♪`, `◉`, `♫` or `◎`, its title, its artist, its source, `Internet radio` for a station, and its length. A favorite whose source is gone is dimmed, its source reading `source removed` or `missing`. The meta row counts each kind, such as `128 tracks  ·  12 albums  ·  5 artists  ·  3 stations`, and the key line reads `x remove · esc back`.

| Key     | Does                                                                                                                 |
|---------|----------------------------------------------------------------------------------------------------------------------|
| `enter` | Plays the favorite tracks from the one under the cursor, plays a station, or opens the album or artist on its source |
| `a`     | Adds the track under the cursor to the queue                                                                         |
| `A`     | Adds every favorite track that can play                                                                              |
| `x`     | Removes the favorite under the cursor at once                                                                        |

**▶ Play**, **⇄ Shuffle** and **+ Add to queue** take the favorite tracks that can play.

## Recently Played

Recently played, the second of gofi's own lists, holds the [history](../../playback/history/), newest first. **↺ Recently played** in the full layout's sidebar opens it as **☆ Favorites** opens Favorites. It holds each play's title, artist and source, with a station's play by what its stream said was on air and the station in the artist's place. **Played** says when it started: `now`, `2 min ago`, `3 h ago`, `yesterday`, a weekday within the last week such as `Sun`, then `2 Oct`, and `14 Aug 2025` for another year. The meta row counts the plays, such as `1,204 plays`, and the newest play shows the `▶` while it is of what plays. `enter` plays the tracks that can play from the one under the cursor, or a station's play's station. A play that counts while the list shows joins it at once.

## Add to Playlist

`P` opens the Add to playlist menu under the row under the cursor: a track, or an album with all its tracks. It lists gofi's own playlists, the newest first. When what you add comes from a music server that lets you change its playlists, the menu lists that server's playlists next, under a rule with the server's name, leaving out those you cannot change. Below a rule come `+ New playlist` and, for a server, `+ New on` and its name, such as `+ New on Navidrome`. `enter` adds to the playlist under the cursor and says so, as in `Added to Late Night` over `Mezzanine · 11 tracks`, and on `+ New playlist` or `+ New on Navidrome` opens the New playlist dialog, which creates the playlist there with what you add. `esc` or `P` closes the menu. A station goes in no playlist: `P` on one says `Not added`.
