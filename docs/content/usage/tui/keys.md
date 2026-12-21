---
title: Keys
description: Every key the TUI binds, globally and in each view
weight: 9
---

gofi's keys are fixed. Keys are named as your terminal sends them: `A` is `shift+a`, and `J`, `K` and `S` are `shift+j`, `shift+k` and `shift+s`.

## Everywhere

These work in every view of the compact and full layouts. The playback keys also work in the [mini player](../#mini).

| Key                  | Does                                                       |
|----------------------|------------------------------------------------------------|
| `1` to `7`           | Artists, Albums, Tracks, Playlists, Queue, Radio, Sources  |
| `/`                  | Search                                                     |
| `o`                  | Now playing view                                           |
| `.`                  | Show what plays: its album at the track, or the Queue      |
| `,`                  | Settings                                                   |
| `L`                  | [Settings › Log](../settings/#log), on the newest error toast's entry |
| `?`                  | Help overlay                                               |
| `q`                  | Close the TUI. See [Closing and quitting](#closing-and-quitting) |
| `Q`, `ctrl+c`        | Quit gofi                                                  |
| `esc`                | Back, or dismiss the toasts first when any show            |
| `tab`, `shift+tab`   | Next or previous panel, in the [full layout](#panel-focus) |
| `ctrl+r`             | Refresh the source, or the station list in the Radio view  |
| `space`              | Play or pause                                              |
| `n`, `p`             | Next track, or restart the track or go back one            |
| `←`, `→`             | Seek 5 seconds back or forward                             |
| `shift+←`, `shift+→` | Seek 30 seconds back or forward                            |
| `+` or `=`, `-`      | Volume up or down 5%                                       |
| `m`                  | Mute, or restore the volume                                |
| `s`                  | Shuffle on or off                                          |
| `r`                  | Repeat off, all, one                                       |

> [!TIP]
> `ctrl+c` quits from anywhere. `q` and `Q` work too, except while the help overlay, a dialog, the Welcome screen or the remove confirmation shows, and while you type a search query, a search in the Radio view's Browse or a setting's field. There they type into the field, or do nothing.

### Closing and Quitting

When gofi runs its own TUI, `q`, `Q` and `ctrl+c` all quit it. When the TUI is open on the [background service](../../desktop/#background-service), `q` closes the TUI and the music plays on, and `Q` and `ctrl+c` quit gofi and stop the music. To make `q` quit gofi too, set **Close with q** to **Quit gofi** in Settings › Desktop, or `gofi config set ui.q quit`.

## Lists

| Key              | Does              |
|------------------|-------------------|
| `↑` `↓`, `k` `j` | Move up or down   |
| `g` or `home`    | First row         |
| `G` or `end`     | Last row          |
| `pgup`, `pgdown` | Up or down a page |
| `enter`          | Open or play      |

## Panel Focus

In the [full layout](../#full), `tab` moves the focus from the sidebar to the main panel and then to the Up next panel, where it shows, and round again. `shift+tab` goes the other way. The panel with focus has its border in the focus colour. The compact layout has only the main panel, so there `tab` moves no focus.

| Panel   | Takes                                                                                                                             |
|---------|-----------------------------------------------------------------------------------------------------------------------------------|
| Sidebar | The list keys move its cursor. `enter` opens the view, browses the source, opens the add source menu, or opens or closes Settings |
| Up next | The list keys move its cursor. `enter`, `x`, `J`, `K`, `c` and `S` do what they do in the [Queue view](#queue-view)               |

The sidebar's cursor starts on the open view, and the Up next panel's on the current entry. The sidebar keeps the focus after `enter`, so `tab` then moves it to the view you opened. A click on the main panel gives it the focus, and a click on an entry of the Up next panel gives that panel the focus with its cursor on the entry. A click on the sidebar opens what its row opens and leaves the focus where it is. Every other key does what it does with the main panel in focus, and the playback keys keep working. Search, a menu or a dialog gives the focus back to the main panel.

## Library Views

| Key                  | View                                                  | Does                                                                         |
|----------------------|-------------------------------------------------------|------------------------------------------------------------------------------|
| `f`                  | Albums, detail, Artists, Tracks, Playlists            | Find albums, artists, tracks or playlists in the source you browse           |
| `ctrl+s`             | Albums, Artists, Tracks, Playlists                    | Source menu                                                                  |
| `[`, `]`             | Albums, Artists, Tracks, Playlists, detail            | Previous or next source                                                      |
| `ctrl+o`             | Albums, Artists, Tracks, Playlists                    | Sort menu                                                                    |
| `F`                  | Albums, Tracks                                        | List the source's favorites alone, or every row again                        |
| `v`                  | Albums, Playlists                                     | List or grid                                                                 |
| `v`                  | Now playing                                           | Details or lyrics                                                            |
| `a`                  | Albums, Artists, Tracks, Playlists, detail            | Add what the cursor is on to the queue                                       |
| `A`                  | Albums, Artists, Tracks, Playlists, detail            | Add the album or playlist, or all the artist's albums                        |
| `*`                  | Albums, Artists, Tracks, detail, Queue, Radio, Search | Mark the row under the cursor as a favorite, or unmark it                    |
| `P`                  | Albums, Artists, Tracks, detail, Queue, Search        | Add the track, or the album with all its tracks, to one of gofi's playlists  |
| `h`, `l`             | Albums and Playlists grids                            | Previous or next card, as `←` and `→` do in the grid                         |
| `←`, `→`             | Artists                                               | Move between the Artists, Albums and Tracks columns                          |
| `esc`                | Albums, detail, Artists                               | Back to the albums or playlists, the previous column, or the search results  |
| `t`                  | Tracks, detail                                        | Select the track under the cursor, or take it out of the selection           |
| `shift+↑`, `shift+↓` | Tracks, detail                                        | Move and select every track from where the selection started                 |
| `esc`                | Tracks, detail                                        | Clear the selection, before it goes back                                     |

`shift+F10`, or the Menu key where your terminal sends it, opens the [context menu](../mouse/#context-menus) of the row under the cursor, at the row, as a right click on it does. In the Queue, the Radio and Sources views, the station finder, Settings › Appearance and Now playing it does the same for their rows, and while the Up next panel has focus it opens the menu of the entry under its cursor. Where the cursor is on no row, it opens the view's own menu.

### Selecting Several Tracks

In the Tracks view, the album and playlist details and the [Queue view](#queue-view) you can select several tracks and act on them together. `t` selects the track under the cursor, and a second `t` takes it out again. `shift+↓` and `shift+↑` move the cursor and select every track from where the selection started, as in a desktop list. With the mouse, a click with `ctrl` held selects one more track, and a click with `shift` held selects the range. The panel's title counts the tracks, such as `Tracks 8,412 · 4 selected`, and each selected track shows `▎` and its text in the accent.

While tracks are selected, `enter` plays them, `a` adds them to the queue, `P` adds them to one of gofi's playlists, and **Play next** in their [context menu](../mouse/#context-menus) queues them next. `*` marks them all as favorites, or unmarks them all when each is one already. `esc` or a plain click clears the selection. A right click or `shift+F10` on a track outside the selection clears it and acts on that track alone.

`.` opens the album of the track that plays with the cursor on the track. A station has no album, so there `.` opens the Queue view at the current entry instead. It does the same when nothing plays or gofi doesn't list the track's source.

In the [Now playing view](../now-playing/), `*` and `P` act on what plays, and so does `*` in the [mini player](../#mini). The Albums, Artists and Tracks views share one source, and the Playlists view keeps its own. [Library views](../library/) says what `enter`, `a` and `A` do in each view, and [Finding in a list](../library/#finding-in-a-list) what `f` finds.

## Playlists View

On gofi's own lists:

| Key      | View                      | Does                                                                        |
|----------|---------------------------|-----------------------------------------------------------------------------|
| `n`      | The list                  | Open New playlist                                                           |
| `e`      | The list, a gofi playlist | Open Rename playlist on the playlist                                        |
| `x`      | The list                  | Delete the playlist under the cursor, after you confirm with `y` or `enter` |
| `X`      | A gofi playlist           | Delete the playlist, after you confirm                                      |
| `x`      | A gofi playlist           | Remove the selected entries, or the entry under the cursor, at once         |
| `J`, `K` | A gofi playlist           | Move the entry under the cursor down or up, and clear the selection         |
| `x`      | Favorites                 | Remove the selected favorites, or the one under the cursor, at once         |

On the list, `n` opens New playlist rather than skipping to the next track. Favorites and Recently played are neither renamed nor deleted.

## Queue View

| Key                  | Does                                                           |
|----------------------|----------------------------------------------------------------|
| `enter`              | Play the entry                                                 |
| `x`                  | Remove the selected entries, or the entry                      |
| `J`                  | Move the entry down, and clear the selection                   |
| `K`                  | Move the entry up, and clear the selection                     |
| `t`                  | Select the entry, or take it out of the selection              |
| `shift+↑`, `shift+↓` | Move and select every entry from where the selection started   |
| `esc`                | Clear the selection                                            |
| `c`                  | Clear everything but the current entry                         |
| `S`                  | Reshuffle what is up next                                      |

The Queue view selects entries as the [track lists](#selecting-several-tracks) select tracks. The selection keeps to its entries as the queue moves or reshuffles. The menu of a selected entry lists Remove, then Add to playlist… and Favorite, which act on every selected entry. The Up next panel selects no entries.

## Radio View

| Key      | Does                                              |
|----------|---------------------------------------------------|
| `enter`  | Play the station                                  |
| `a`      | Add the station to the queue                      |
| `n`      | Open Add station                                  |
| `e`      | Open Edit station on the station under the cursor |
| `i`      | Open Import M3U/PLS                               |
| `b`      | Open Browse                                       |
| `ctrl+r` | Reload the stations                               |

In the Radio view, `n` opens Add station rather than skipping to the next track, and `ctrl+r` reloads the stations rather than the source.

In Browse:

| Key      | Does                             |
|----------|----------------------------------|
| `enter`  | Play the station                 |
| `a`      | Add the station to your stations |
| `/`      | Move to the search field         |
| `f`      | Open the tag picker              |
| `ctrl+o` | Open the sort picker             |
| `ctrl+r` | Ask radio-browser.info again     |
| `esc`    | Back to the Radio list           |

The search field takes every key but `ctrl+c`, and `enter`, `esc`, `tab` or `↓` leave it. In a picker's menu, `←` and `→` move to the picker beside, `enter` chooses, and `esc`, `f` or `ctrl+o` close it. In Import M3U/PLS, `space` checks a station and `a` checks them all. [Radio view](../radio/) has the details.

## Sources View

| Key     | Does                                                                                                                |
|---------|---------------------------------------------------------------------------------------------------------------------|
| `n`     | Open the add source menu: **Jellyfin**, **Navidrome / Subsonic**, **Plex**, **SoundCloud**, **YouTube**             |
| `e`     | Open the [Edit dialog](../../../sources/#editing-sources), or Settings › Library on Local                                   |
| `enter` | Sign in again, or test the server. On a SoundCloud card or a YouTube card whose Google account is on, sign in again |
| `t`     | Test the server, or the YouTube or SoundCloud source                                                                |
| `i`     | Put the source in searches of every source, or leave it out                                                         |
| `x`     | Remove the server, after you confirm with `y` or `enter`                                                            |

The panel's first row lists these keys, `n add · e edit · t test · i in search · x remove`. In the Sources view, `n` does not skip to the next track, and `pgup` and `pgdown` jump to the first and last card.

## Search

| Key                 | Does                                                 |
|---------------------|------------------------------------------------------|
| `↓`, `tab`, `enter` | From the query to the results                        |
| `esc`, `/`          | From the results back to the query                   |
| `esc` in the query  | Close Search                                         |
| `tab`               | Next source's results                                |
| `→`, `←`            | One source's results, or every source again          |
| `[`, `]`            | Previous or next scope                               |
| `enter`             | Play the track or album, or open the artist's albums |
| `a`                 | Add the track or album to the queue                  |

While you type a query, every key goes into it, except `ctrl+c`. A [find](../library/#finding-in-a-list) on `f` takes the same keys.

## Settings

In the section list:

| Key                 | Does                            |
|---------------------|---------------------------------|
| `↑` `↓`, `j` `k`    | Show the section above or below |
| `enter`, `→` or `l` | Open the section's controls     |
| `esc`, `,`          | Close Settings                  |

In a section:

| Key              | Does                                                                        |
|------------------|-----------------------------------------------------------------------------|
| `↑` `↓`, `j` `k` | Move between the rows, or in Appearance preview the previous or next theme  |
| `←` `→`, `h` `l` | Change a choice or a number, or move between a row's buttons                |
| `enter`          | Take the next choice or press the button, or in Appearance keep the theme   |
| `esc`            | Put back the theme you had in Appearance, or go back to the section list    |
| `i`              | Import a theme, in Appearance                                               |
| `n`              | Make a new theme from the one under the cursor, in Appearance               |
| `e`              | Edit the theme under the cursor, or a copy of a built-in one, in Appearance |
| `,`              | Close Settings                                                              |

[Settings view](../settings/) lists the rows of each section.

In the theme editor, `↑` `↓` move between the tokens, `←` `→` switch columns or nudge the focused stepper, `enter` edits the token's colour, `tab` and `shift+tab` move between the controls, `ctrl+s` saves and `esc` cancels. It takes every key but `ctrl+c`. [Making a theme](../../themes/#making-a-theme) has the details.

## Menus and Dialogs

In the source, sort, add source and Add to playlist menus, `↑` `↓` or `k` `j` move, `enter` chooses, and `esc` closes, as does the key that opened the menu. `q`, `Q` and `ctrl+c` close or quit from a menu as they do elsewhere. In a dialog, `tab` and `↓` move to the next control, `shift+tab` and `↑` to the one before, `enter` presses the control in focus or moves on from a field, and `esc` closes it. Fields take `←` `→`, `home` or `ctrl+a`, `end` or `ctrl+e`, `backspace`, `delete`, `ctrl+u` to clear up to the cursor, and paste. A dialog that asks before it removes, deletes or unlinks something takes `y` to go ahead and `n` or `esc` to cancel.

In Add YouTube and Edit YouTube, `space` or `enter` checks or unchecks the **Browser cookies** or **Google account** row in focus, and the **Browser** and **Profile** pickers take `←` `→` or `space` to step through their choices, and `enter` to open a menu of them all. In that menu, `↑` `↓` or `k` `j` move, `enter` or `space` chooses, and `esc` closes it without choosing. [Choosing the browser and profile](../../../sources/youtube/#choosing-the-browser-and-profile) has the details.
