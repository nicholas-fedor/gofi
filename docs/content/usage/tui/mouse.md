---
title: Mouse
description: What a click, a double-click, the wheel and a drag do in each part of the TUI
weight: 10
---

gofi takes the mouse by default. A click selects, a double-click plays or opens, the wheel scrolls, and a click, a drag or the wheel on the progress bar seeks. The middle button over a player plays or pauses, and on a row it adds the row to the queue. The left button clicks, and the right button opens a [context menu](#context-menus). A double-click is two clicks on the same row within 400 milliseconds. A double-click on a control that turns something on or off acts once, as one click does. That covers play and pause, shuffle, the favorite star, the volume's mute, Settings and the player's track, which opens Now playing or its artist or album. The skip controls and repeat take every click.

The row, tab or button under the pointer lifts a step, so you can see what a click would hit. A row on the panel's background takes the surface colour, a sidebar row takes the lighter surface, and a button's text takes the accent. The cursor row and a chosen button keep their look. While a menu is open, its entry under the pointer is highlighted instead, and while a dialog is open, only the dialog's own controls lift. Rows and buttons stay as they are while the terminal is in the background.

Text cut short with `…`, such as a long album title in its column, shows in full where the pointer rests on it for half a second. It unfolds from where it starts, over the cells after it, and a key, a click or the wheel folds it again.

## Everywhere

| Where                                                             | Does                                                                                                                                  |
|-------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------|
| The player's shuffle, previous, play, next and repeat controls    | What `s`, `p`, `space`, `n` and `r` do, anywhere in the box of the boxed play or pause, and on both cells of shuffle and repeat          |
| The player's favorite star                                        | Marks what plays as a favorite, or unmarks it, on both cells of the star                                                              |
| The volume, `♪ 72%`                                               | The wheel changes it by 1% a notch. A click mutes, as `m` does, and a second click unmutes                                            |
| The progress bar                                                  | A click seeks to where you clicked. A drag moves the knob, and seeks when you let go. The wheel seeks 5 seconds a notch, on up and back down |
| The length at the end of the progress, such as `6:05`             | Shows the time left, as `-3:58`, in every player. A second click shows the length again                                               |
| The player's cover or title                                       | Opens or closes the Now playing view                                                                                                  |
| The player's artist                                               | Opens the artist's albums on the track's source, where gofi lists it. Elsewhere it does what the title does                           |
| The player's album, such as `Mezzanine · 1998`                    | Opens the album on the track's source, where gofi lists it. Elsewhere it does what the title does                                     |
| **Next** and the next track                                       | Opens the Queue view                                                                                                                  |
| The player's title, artist, album, bar or controls, middle button | Plays or pauses, as `space` does                                                                                                      |
| `Albums` in the breadcrumb `gofi › Albums › Dummy`                | Goes back to that place, as `esc` does as many times. The last part takes no click                                                    |
| The search box in the header                                      | Opens Search                                                                                                                          |
| The search scope, such as `all sources ▾`                         | Searches the next scope, as `]` does                                                                                                  |
| `? help`                                                          | Opens the help overlay. A click anywhere closes it                                                                                    |
| A toast                                                           | Dismisses it                                                                                                                          |

The progress bar seeks only in a track whose length gofi knows, and never in a station.

## Sidebar and Tabs

In the full layout, a click on a view in the sidebar or on **SOURCES** opens it, a click on **☆ Favorites** or **↺ Recently played** opens that list of gofi's own, a click on a source makes it the one you browse, as [Choosing the source](../library/#choosing-the-source) says for the Playlists view and YouTube, **+ Add source** opens the Sources view with the add source menu, and **⚙ Settings** opens or closes Settings. In the compact layout, a click on a tab opens its view.

## Views

| View            | Click                                                | Double-click                                                                                                              | Wheel                                                                                |
|-----------------|------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------------|
| Albums          | Selects                                              | Opens the album                                                                                                           | Scrolls the list. The grid, a card row anywhere in the panel. Sideways, moves a card |
| Album detail    | Selects a track, and clears the selection            | Plays from that track                                                                                                     | Scrolls the tracks                                                                   |
| Playlists       | Selects                                              | Opens the playlist                                                                                                        | Scrolls the list. The grid, a card row anywhere in the panel. Sideways, moves a card |
| Playlist detail | Selects a track, and clears the selection            | Plays from that track                                                                                                     | Scrolls the tracks                                                                   |
| Artists         | Focuses the column and selects                       | Does what `enter` does                                                                                                    | Scrolls the column under the pointer. Sideways, moves to the next or previous column |
| Tracks          | Selects, and clears the selection. See below         | Plays from that track                                                                                                     | Scrolls the list                                                                     |
| Queue           | Selects, and clears the selection                    | Plays the entry                                                                                                           | Scrolls the list                                                                     |
| Radio, Browse   | Selects                                              | Plays the station                                                                                                         | Scrolls the list                                                                     |
| Sources         | Focuses the card, or presses a button on it          | Presses its **Sign in** or **Test** button, **Sign in** on a SoundCloud card or a YouTube card whose Google account is on | Scrolls the cards                                                                    |
| Search          | Selects a result                                     | Does what `enter` does                                                                                                    | Scrolls the results                                                                  |
| Settings        | Opens a section, moves to a row, or previews a theme | Keeps the theme                                                                                                           | Moves, and previews a theme                                                          |
| Up next panel   | Focuses the panel and selects                        | Plays the entry                                                                                                           | Scrolls                                                                              |
| Now playing     | Opens what a [link](../now-playing/#links) names   | Plays an UP NEXT entry                                                                                                    |                                                                                      |

The middle button on a row puts the cursor on it and adds it to the queue, as the row's **Add to queue** entry in its [context menu](#context-menus) does. On a track you [selected](../keys/#selecting-several-tracks) it adds every selected track. A row whose menu has no **Add to queue**, such as a Queue entry, takes no middle click.

In the Tracks view, the album and playlist details and the Queue view, a click with `ctrl` held adds the track to the [selection](../keys/#selecting-several-tracks), or takes it out, and a click with `shift` held selects every track from where the selection started. Kitty, WezTerm and Ghostty keep `shift` and a click for their own text selection unless set otherwise. In Ghostty, set `mouse-shift-capture = true` to pass it to gofi.

The panels' borders have more controls:

- **Albums**: **≡ List** and **▦ Grid** switch the view, the source picker opens the source menu, the sort picker the sort menu, and **☆ favorites** lists the favorites alone, as `F` does. A click on the **Album**, **Artist**, **Year** or **Added** column title sorts by Name, Artist, Year or Recently added, when the source offers that order.
- **Playlists**: **≡ List** and **▦ Grid** switch the view, the source picker opens the source menu, and the sort picker the sort menu. A click on the **Playlist** or the **Tracks** (or **Videos**) column title sorts by name or by count, or runs that order the other way.
- **Artists**: the source picker opens the source menu, and the sort picker the sort menu. A click on the **Artists** column title sorts by name, or runs that order the other way.
- **Album and playlist detail**: **▶ Play**, **⇄ Shuffle** and **+ Add to queue**, and `esc back`.
- **Tracks**: the source picker opens the source menu, the sort picker the sort menu, and **☆ favorites** lists the favorites alone, as `F` does. A click on the **Title**, **Artist**, **Album** or **Length** column's title sorts by it, when the source offers that order.
- **Now playing**: **Details** and **Lyrics** show the view's [details or lyrics](../now-playing/#lyrics). Over lyrics that are not synced, the wheel scrolls them.
- **Queue**: **⇄ Shuffle** reshuffles what is up next, **↻ Repeat** cycles the repeat mode, and **Clear** clears the queue but the current entry.
- **Radio**: **+ Add station**, **Import M3U/PLS** and **Browse ›** do what `n`, `i` and `b` do. In [Browse](../radio/#browse), a click on the search field focuses it, a click on a filter or the sort picker opens its menu, and a click on `esc back` goes back to the list.
- **Sources**: **+ Add source** opens the add source menu of **Jellyfin**, **Navidrome / Subsonic**, **Plex**, **SoundCloud** and **YouTube**. Each card has its **Sign in** or **Test** button, or both on a SoundCloud card or a YouTube card whose Google account is on, then **Edit** and **Remove**, as [The Sources view](../../../sources/#the-sources-view) lists. The Local card has **Edit** alone.
- **Search**: a click on a source's header shows that source's results alone, or every source again.
- **Settings**: a click on a choice chooses it, on a stepper's `‹` or `›` steps it, and on a button presses it. In Appearance, **Import…** opens the Import theme dialog, **Export…** saves the theme under the cursor, and **Auto**, **Dark** and **Light** preview that appearance.

In the source, sort and add source menus and Browse's picker menus, the entry under the pointer is highlighted as the pointer moves, a click chooses an entry, and a click outside closes the menu. The [context menus](#context-menus) and the Add to playlist menu follow the pointer the same way. In a dialog, a click on a field focuses it and a click on a button presses it. In Add YouTube and Edit YouTube, a click on the **Browser cookies** or **Google account** row checks or unchecks it, a click on a dimmed field checks its row, a click on the browser or profile picker opens its menu, and a click on an entry chooses it. That menu follows the pointer too. In Import M3U/PLS, a click on a station checks or unchecks it. The wheel moves through the stations of Import M3U/PLS and the open browser or profile menu of Add YouTube and Edit YouTube. Every other dialog drops the wheel. While a menu or dialog is open, clicks elsewhere do nothing else.

## Scrollbars

A list that runs past the rows the panel shows has a scrollbar in its last column, inside the panel's right border. The thumb's size shows how much of the list fits, and its place shows where the rows on screen sit in it. It shows in the accent colour while its panel has the focus. These have one:

- the Albums and Playlists lists, grids and details
- each column of the Artists view
- the Tracks view
- the Radio list and Browse
- the Queue view and the Up next panel
- the results of a search of one source
- the Sources cards, which scroll a card at a time

| On the scrollbar | Does                                                                                    |
|------------------|-----------------------------------------------------------------------------------------|
| A click          | Jumps there, with the thumb's middle under the pointer                                  |
| A drag           | Moves the list as the pointer moves. The point you grabbed stays under it               |
| The wheel        | Scrolls the list 3 rows a notch                                                         |

The scrollbar and the wheel scroll the list and leave the cursor on its row, even when the row scrolls out of view. The next key that moves the cursor moves it from that row and scrolls back to show it. A click on a row picks that row. Over the lists that have a scrollbar, the wheel scrolls the list in the same way, even while every row fits.

A drag moves the list a cell of the scrollbar at a time, which in a long list skips many rows. In a terminal that reports the pointer in pixels, such as Ghostty, gofi turns those reports on, and a drag follows the pointer within a cell. gofi turns them off again as it leaves the terminal.

Your local files list as the thumb moves, in any order. A source that gofi asks over the network, such as a media server, waits: while a drag moves the thumb, its list shows the rows it has already loaded and `…` for the rest, and loads the rows under the thumb once the thumb rests for a moment or you let go. A fast drag through a long list then loads only the rows you stop on from the server.

A list whose rows all fit has no scrollbar. Where a source does not say how many rows a list holds, the scrollbar covers the rows loaded so far and grows as more come in.

## Context Menus

A right click on a track in the Tracks view, the album detail or the search's results puts the cursor on it and opens its menu below the pointer, titled with the track. The menu opens above the pointer near the panel's bottom, and to its left near the panel's right edge.

```text
╭─ Glory Box ─────────────╮
│ Play              enter │
│ Play next               │
│ Add to queue          a │
│ Add album             A │
│ Add to playlist…      P │
│ Favorite              * │
│ Copy                    │
│ Details…                │
│─────────────────────────│
│ Go to album             │
│ Go to artist            │
╰─────────────────────────╯
```

A right click on a track you [selected](../keys/#selecting-several-tracks) opens the menu of every selected track instead, titled with their count, such as `4 tracks`. It holds Play, Play next, Add to queue, Add to playlist… and Favorite, which act on them all. Favorite reads Unfavorite when each selected track is a favorite. In one of your playlists it also holds Remove, and in Favorites the menu counts favorites. A right click on a track outside the selection clears it.

Each entry does what the key at its right does on the row. Play next queues the track right after what plays, ahead of the rest of the queue, whether the queue shuffles or not. A track the search found has no Add album, as `A` adds nothing there. Favorite reads Unfavorite on a favorite, and shows only while gofi keeps favorites. Go to album and Go to artist show where the track's source names them and gofi lists that source. Go to album opens the album with the cursor on the track.

Copy puts the track's artist and title on the clipboard, as Artist - Title, and a toast shows what it copied. gofi sends the text with the terminal's OSC 52 sequence, so it also reaches your own clipboard over SSH. Some terminals ask first or need a setting turned on, as iTerm2 does. Some, such as GNOME Terminal and Apple's Terminal, do not support it, and the copy does nothing there.

Details… opens the track's details over the main panel, titled with the track. `enter`, `esc` or a click on **Close** closes them. A detail the track lacks takes no row. The details are:

- The artist, album, year and genre.
- The track's place on its album, and its length.
- The format, and the ReplayGain the track's tags give.
- The source.
- How often you played it: gofi's own count, and the server's on Navidrome and other Subsonic servers, Jellyfin and Plex, which counts plays from every app. When it last played, the later of the two. A track never played takes no row. The counts come in a moment after the dialog opens.
- For the local files, the track's file.

```text
╭─ Dissolved Girl ─────────────────────────────────────────────────────╮
│                                                                      │
│  Artist      Massive Attack                                          │
│  Album       Mezzanine                                               │
│  Year        1998                                                    │
│  Genre       Trip hop                                                │
│  Track       track 6                                                 │
│  Length      6:05                                                    │
│  Format      FLAC · 16-bit · 44.1 kHz · 1,011 kbps                   │
│  ReplayGain  track −8.2 dB · album −7.1 dB                           │
│  Source      Local                                                   │
│  Plays       12 · last played yesterday                              │
│  File        /music/Massive Attack/Mezzanine/06 Dissolved Girl.flac  │
│                                                                      │
│                                                              Close   │
│                                                                      │
╰──────────────────────────────────────────────────────────────────────╯
```

A right click on an album in the Albums view, a row of the list or a card of the grid, opens the album's menu.

```text
╭─ Moon Safari ───────────╮
│ Open              enter │
│ Play                    │
│ Shuffle                 │
│ Add to queue          a │
│ Add to playlist…      P │
│ Favorite              * │
│ Copy                    │
│─────────────────────────│
│ Go to artist            │
╰─────────────────────────╯
```

Open opens the album, as `enter` does. Play plays the album from its first track in place of the queue, and Shuffle turns shuffle on first, as the album's **▶ Play** and **⇄ Shuffle** buttons do. Copy copies the album as Artist - Album. Go to artist shows where the album's source gives its artist and gofi lists that source.

In the Artists view, a right click on a row moves the focus to its column, as a click does, and opens the row's menu. An artist's menu holds Open, Add to queue, Favorite and Copy, which copies the artist's name. It has no Add to playlist…, as a playlist takes no artist.

```text
╭─ Massive Attack ────╮
│ Open          enter │
│ Add to queue      a │
│ Favorite          * │
│ Copy                │
╰─────────────────────╯
```

An album in the Albums column offers Play, which plays it as `enter` does there, Play next, which queues the whole album right after what plays, and Add to queue, then the album's other entries. A track in the Tracks column offers the track menu.

In the Playlists view, a right click on a playlist's row or card opens its menu with Open, Play, Shuffle and Add to queue. Play and Shuffle play the tracks that can play, as the playlist's **▶ Play** and **⇄ Shuffle** buttons do. One of gofi's own playlists adds Rename… and Delete…, which open the same dialogs as `e` and `x`.

```text
╭─ Late Night ────────╮
│ Open          enter │
│ Play                │
│ Shuffle             │
│ Add to queue      a │
│ Rename…           e │
│ Delete…           x │
╰─────────────────────╯
```

In a playlist's detail, a right click on a track opens its menu with Play, Play next, Add to queue and Add playlist, which adds the whole playlist as `A` does there. In one of gofi's own playlists, Move up, Move down and Remove follow, as `K`, `J` and `x` do. The first entry has no Move up and the last has no Move down.

```text
╭─ Roads ─────────────────╮
│ Play              enter │
│ Play next               │
│ Add to queue          a │
│ Add playlist          A │
│ Move up               K │
│ Move down             J │
│ Remove                x │
│ Add to playlist…      P │
│ Favorite              * │
│ Copy                    │
│ Details…                │
╰─────────────────────────╯
```

Every row of Favorites is a favorite, and its menu offers Unfavorite. A favorite album or artist offers Open, as `enter` does there, and a favorite album also offers Add to playlist… and Go to artist. A station in Favorites or Recently played offers Play, and no Copy, as gofi keeps no stream address for it there.

A right click on an entry in the Queue view or the Up next panel opens its menu with Play, Move up, Move down and Remove, as `enter`, `K`, `J` and `x` do. The first entry has no Move up and the last has no Move down. Add to playlist…, Favorite, Copy, Details… and the places follow, as in the track menu, and act on that entry, even in the Up next panel. A station takes no Add to playlist…, and its Copy address copies its stream address.

```text
╭─ Teardrop ──────────────╮
│ Play              enter │
│ Move up               K │
│ Move down             J │
│ Remove                x │
│ Add to playlist…      P │
│ Favorite              * │
│ Copy                    │
│ Details…                │
╰─────────────────────────╯
```

A right click on a player's title, artist or album, or on the title, artist, album or source line of the Now playing view, opens the menu of what plays. Pause, or Play while it is paused, Next and Previous do what `space`, `n` and `p` do. Stop stops playback and keeps the queue, as [`gofi stop`](../../../reference/cli-reference/stop/) does, and `space` then plays the track again from its start. Sleep timer… shows the [sleep timer](../../playback/sleep-timer/)'s choices in the menu's place: 15, 30 or 45 minutes, an hour, two hours, End of track, and Off while a timer is set. Add to playlist…, Favorite, Copy, Details… and the places act on the current item. Open Now playing shows while that view is closed, and Open Queue opens the Queue view. With nothing playing there is no menu.

```text
╭─ Dissolved Girl ────────╮
│ Pause             space │
│ Stop                    │
│ Sleep timer…            │
│ Next                  n │
│ Previous              p │
│ Add to playlist…      P │
│ Favorite              * │
│ Copy                    │
│ Details…                │
│─────────────────────────│
│ Open Now playing      o │
│ Open Queue            5 │
╰─────────────────────────╯
```

In the Radio view, a right click on a station opens its menu with Play, Add to queue and Edit…, as `enter`, `a` and `e` do. Edit station also removes the station. Favorite, or Unfavorite on a favorite, follows while gofi keeps favorites. Copy address comes last and copies the station's stream address. In Browse, a station it found offers Play, Add to stations, Favorite and Copy address.

```text
╭─ FIP ───────────────╮
│ Play          enter │
│ Add to queue      a │
│ Edit…             e │
│ Favorite          * │
│ Copy address        │
╰─────────────────────╯
```

In the Sources view, a right click on a card opens its menu with the card's buttons: Test, Sign in…, Edit… and Remove…, as the card shows them. Include in search or Leave out of search follows, as `i` does. A server with an address ends with Copy address, which copies it.

```text
╭─ Navidrome ────────────╮
│ Test                 t │
│ Edit…                e │
│ Remove…              x │
│ Leave out of search  i │
│ Copy address           │
╰────────────────────────╯
```

In Settings › Appearance, a right click on a theme moves the cursor to it, which previews it, and opens its menu with Use theme, New from this…, Edit… and Export…. They do what `enter`, `n`, `e` and the Export… button do.

A right click on the main panel where it shows no row, such as below a short list, opens the view's own menu, titled with the view:

| View | Entries |
|------|---------|
| Albums, Playlists | Show as grid or Show as list, Sort…, Source…, Find…, Refresh. gofi's own lists offer New playlist… before Source…, and no Find…. |
| Tracks, Artists | Sort…, Source…, Find…, Refresh |
| Queue | Shuffle, Repeat with the mode it switches to, Clear |
| Radio | Add station…, Import M3U/PLS…, Browse, Refresh |
| Sources | Add source |

```text
╭─ Queue ───────╮
│ Shuffle     S │
│ Repeat one  r │
│ Clear       c │
╰───────────────╯
```

`shift+F10`, or the Menu key where the terminal sends it, opens the same menu for the row under the cursor, at the row, or the view's own menu where the cursor is on no row.

In every menu, `↑` `↓` or `k` `j` move, `enter` or a click chooses, and `esc` or a click outside closes the menu. A right click on another row opens that row's menu instead.

## The Mini Player

In the mini player, the controls, the volume and the progress bar work as above, and in the queue above the player a click moves the cursor, a double-click plays, and the wheel moves.

## Turning the Mouse Off

While gofi takes the mouse, the terminal's own text selection does not get the clicks. To leave the mouse to the terminal:

```bash
gofi config set ui.mouse false
```

The change takes effect when gofi next starts.
