---
title: The TUI
description: gofi's terminal interface, its layouts for every terminal size, and its views
weight: 2
---

`gofi` with no arguments opens the terminal interface. It fits itself to the terminal's size, from a full layout with a sidebar down to a mini player of a few lines, and redraws as you resize.

## Layouts

| Terminal size                | Layout                                                                            |
|------------------------------|-----------------------------------------------------------------------------------|
| 180 columns or more, 28 rows | Full, plus an Up next panel on the right                                          |
| 120 columns or more, 28 rows | Full: a sidebar, the main panel, and a Now playing panel along the bottom         |
| 80×24 or more                | Compact: a tab strip, the main panel, and a player along the bottom               |
| 30×5 or more                 | Mini: a player anchored to the bottom, with the queue above it when there is room |
| Smaller                      | `Window too small` and `needs at least 30×5`                                      |

A terminal at least 120 columns wide but under 28 rows uses the compact layout, and one under 80 columns or under 24 rows uses the mini player whatever its other size.

### Full

The header shows `gofi`, where you are, such as `gofi › Albums › Mezzanine`, the search box and `? help`, with the [sleep timer](/playback/sleep-timer/)'s time left before `? help` while one is set. Below it:

- **The sidebar**, titled Library, lists the views with their keys: Artists `1`, Albums `2`, Tracks `3`, Playlists `4`, Queue `5` with the number of entries, and Radio `6`. Below them, **☆ Favorites** and **↺ Recently played** open those lists of gofi's own, as [Favorites](/tui/library/#favorites) and [Recently played](/tui/library/#recently-played) say. Under **SOURCES** (`7`) are your sources, each with a [status mark](/tui/library/#choosing-the-source) and a [count that follows the open view](#sidebar-counts), then **+ Add source**, which opens the [add source menu](/sources/#adding-sources), and **⚙ Settings** at the bottom. The source the open view browses is marked. gofi's own playlists are no source here. The sidebar marks none while the Playlists view shows them.
- **The main panel** shows the open view.
- **The Up next panel**, from 180 columns, lists the whole queue, with the played entries dimmed, the current one marked `▶`, and each length at the right.
- **The Now playing panel** along the bottom has the cover, the title, artist, album and year, the shuffle, previous, play or pause, next and repeat controls, with the [shuffle and repeat icons](#shuffle-repeat-and-favorite) beside the skips, the [favorite star](#shuffle-repeat-and-favorite) after repeat, the volume as `♪ 72%`, the next track at the right, the source of the current track, and the progress bar with the elapsed and total time.

A title too long for its space scrolls around in the player, and in the row under the cursor of the panel with focus. It rests cut short with `…` for a moment, then moves a cell at a time with three spaces between its end and its start, and rests again. Everywhere else it stays cut short, and with **Motion** off in **Settings › Advanced** (`ui.motion`) every title does.

`tab` and `shift+tab` move the focus between the sidebar, the main panel and the Up next panel, and the panel with focus takes the list keys. [Panel focus](/tui/keys/#panel-focus) lists what each panel takes.

#### Sidebar Counts

Each source's count follows the open view: its artists in the Artists view, its albums in the Albums view and an album's detail, its tracks in the Tracks view, and its playlists in the Playlists view and a playlist's detail. The Queue, Radio and Sources views, Search, Now playing and Settings show the album counts.

gofi never asks a server for anything only to count it. A server's count shows once you have browsed that view on it since gofi started, and is blank until then. Local counts its artists, albums and tracks from its index from the start, and has no playlists to count. YouTube and SoundCloud count only their playlists, so their rows are blank in every view but Playlists. A server that does not say how many it holds, such as a Subsonic server's tracks, shows its count once the view has listed them to the end.

Cover art shows in the full and compact layouts: in the Now playing view, the album and playlist details, and the albums and playlists grids. The full layout's Now playing panel shows the playing album's cover too. It needs a terminal with 256 colours or truecolor. On a terminal with 16 colours, and with the Terminal theme, a placeholder takes the cover's place. [Cover art](#cover-art) says how sharp it draws.

### Compact

The header is the same. Below it, a tab strip, ` 1 Artists ` to ` 7 Sources `, picks the view, and a five-row player along the bottom has the track, the controls, the volume, the next track and the progress bar. The compact player has no cover.

### Mini

The mini player is for a small terminal split, such as a corner of a tiling window manager. From the bottom up, it grows with the terminal's height:

| Rows | Shows                                                                  |
|------|------------------------------------------------------------------------|
| 5    | The title and artist, and the controls with the elapsed and total time |
| 6    | Adds the volume and the progress bar                                   |
| 7    | Adds a blank row before the progress bar                               |
| 8    | Adds the queue above a divider                                         |
| 12   | Adds an **UP NEXT** header with the number and length of what follows  |
| 14   | Adds a title bar                                                       |

From 60 columns the player uses the same block as the compact layout, and from 80 the divider reads Now playing.

The playback keys work in the mini player: `space`, `n`, `p`, `s`, `r`, the seek and volume keys, `m`, `ctrl+r` and `q`. `*` marks what plays as a favorite, or unmarks it. `↑` `↓`, `j` `k`, `g` `G` move in the queue above the player, and `enter` plays the entry under the cursor. The views, Search, the help overlay, toasts and dialogs need the compact or full layout. Shrinking the terminal to the mini player closes the menus, the help overlay, Now playing, Settings and Search.

## Shuffle, Repeat and Favorite

Shuffle and repeat are icons two cells wide beside the skip controls, at every player size. The favorite star follows repeat, two cells after it. Where the terminal draws pictures, as it does for [cover art](#cover-art), they are pictures the size of the skip controls. Elsewhere, and with the Terminal theme, they are the glyphs `⇄`, `↻`, `↻1`, `☆` and `★` in the same cells. An icon takes the accent colour while its mode is on, is dim while it is off, and takes the border colour while nothing plays. Repeat one is the loop with a 1 in it, in the same two cells, so nothing after it moves. A click on either cell of an icon does what `s` or `r` does.

The star is filled in the accent colour while what plays is a [favorite](/playback/favorites/), and an outline otherwise. A click on it marks what plays as a favorite, or unmarks it. Where the row has no room for the star and what follows it, the star gives way, so the volume, the length and the LIVE badge keep their place. In the mini player, `*` marks what plays at every width.

## Cover Art

gofi draws covers at the terminal's own resolution when the terminal can show pictures, and as half-block pixels, two to a cell, when it cannot. It asks the terminal which it can do as it starts, and logs the answer to `gofi.log` as `cover art`.

| Terminal                                                     | Covers draw with |
|--------------------------------------------------------------|------------------|
| kitty, Ghostty                                               | kitty graphics   |
| Konsole, WezTerm, VS Code, and others that report sixel      | sixel            |
| Others, and any terminal inside zellij or GNU screen         | half blocks      |

- **tmux:** gofi asks the terminal tmux runs in. kitty graphics need `set -g allow-passthrough on` in your tmux configuration, and sixel needs a tmux with sixel built in. Without passthrough, covers draw as half blocks.
- **VS Code:** turn on `terminal.integrated.enableImages`, then open a new terminal.
- **Sixel** sends a cover again each time it moves on screen, such as when the albums grid scrolls, which is slower over a remote connection than kitty graphics.

`ui.cover_art`, **Cover art** in **Settings › Advanced**, picks for the terminal: `auto` by default, or `kitty`, `sixel` or `blocks`. It picks how the player draws its [shuffle, repeat and favorite icons](#shuffle-repeat-and-favorite) too. A terminal that draws kitty graphics without Unicode placeholders, such as Konsole, WezTerm or VS Code, shows broken cells with `kitty`, so leave those on `auto` or `sixel`.

## Views

| Key | View                                           | Covers                                                 |
|-----|------------------------------------------------|--------------------------------------------------------|
| `1` | [Artists](/tui/library/#artists)               | Artists, their albums and tracks, side by side         |
| `2` | [Albums](/tui/library/#albums)                 | Albums as a list or a grid, and the album detail       |
| `3` | [Tracks](/tui/library/#tracks)                 | Every track of the source                              |
| `4` | [Playlists](/tui/library/#playlists)           | The playlists of gofi, a server, YouTube or SoundCloud |
| `5` | [Queue](/tui/queue/)                           | What plays and what is up next                         |
| `6` | [Radio](/tui/radio/)                           | Your stations, and Browse for more                     |
| `7` | [Sources](/sources/#the-sources-view)          | Your music folders and servers                         |
| `/` | [Search](/tui/search/)                         | Every source at once, or one                           |
| `f` | [Find](/tui/library/#finding-in-a-list)        | One kind of match, in the source you browse            |
| `o` | [Now playing](/tui/now-playing/)               | The current track in detail                            |
| `,` | [Settings](/tui/settings/)                     | Playback, library, theme, sources and more             |
| `?` | [Help](/tui/help-and-toasts/#the-help-overlay) | The main keys                                          |

gofi starts in the Albums view, browsing your music folders. [Keys](/tui/keys/) lists every key, and [Mouse](/tui/mouse/) every click.

The terminal's title shows the track that is playing, as `Angel · gofi`, or `gofi` when nothing is.
