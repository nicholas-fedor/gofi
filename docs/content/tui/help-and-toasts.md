---
title: Help and Toasts
description: The help overlay and the toasts that report problems
weight: 8
---

## The Help Overlay

`?` opens the help overlay over the screen, or a click on `? help` in the header. The screen behind it dims, as it does behind an open dialog. The theme editor is the one dialog that leaves the screen as it is, since it previews your theme there. `?`, `esc` or a click anywhere closes it. While it shows, it takes every key except `ctrl+c`, so `q` does not quit.

It lists the main keys in three groups, side by side when the terminal is wide enough. A view with keys of its own adds a fourth group, named for it, with the keys it takes as it shows:

```text
GLOBAL

?         this help
/         search
f         find in list
1–7       library views
o         now playing
,         settings
tab       next panel
q         close
Q         quit gofi
ctrl+r    refresh source
ctrl+s    source menu
ctrl+o    sort menu
```

```text
PLAYBACK

space     play / pause
n  p      next / prev track
← →       seek ±5 s
⇧← ⇧→     seek ±30 s
+ −       volume
s  r      shuffle / repeat
m         mute
.         show playing
```

```text
LISTS

↑↓ j k    move
g G       top / bottom
enter     open / play
a         add to queue
A         add album
v         list / grid
esc       back
[ ]       change source
*         favorite
P         add to playlist
⇧F10      menu
t ⇧↑↓     select
```

| Where                          | Its group                                                                |
|--------------------------------|--------------------------------------------------------------------------|
| Sources                        | `n` add, `e` edit, `t` test, `i` in search, `x` remove                   |
| Queue                          | `K` `J` move, `x` remove, `c` clear, `S` shuffle                         |
| Radio, while the stations show | `n` add station, `e` edit, `i` import, `b` browse                        |
| Radio, while Browse shows      | `/` search, `f` filter, `ctrl+o` sort, `a` add station, `ctrl+r` refresh |
| Playlists, over gofi's lists   | `n` new playlist, `e` rename, `x` delete                                 |
| One of your playlists          | `K` `J` move, `x` remove, `e` rename, `X` delete                         |
| Favorites                      | `x` remove                                                               |
| Now playing                    | `v` details / lyrics, `↑↓` `j` `k` scroll lyrics                         |

Elsewhere the overlay shows only the first three groups.

Its footer covers the mouse: `Mouse: click selects · double-click plays · right-click opens a menu · scroll · click the bar to seek`.

In a short window the overlay leaves out its blank rows first, then its footer, and its lowest keys only after that. Without the footer, `esc close` shows in the overlay's bottom border. At 80×24 every key still shows this way.

[Keys](/tui/keys/) lists every key, including `pgup` and `pgdown`, which the overlay leaves out. Its `tab  next panel` moves the [focus](/tui/keys/#panel-focus) between the sidebar, the main panel and the Up next panel of the full layout. The compact layout has no other panel, so there `tab` only moves between the groups of search results and between the controls of a dialog, as it does in every layout.

The help overlay opens only in the compact and full layouts, and not while a menu or dialog is open or while you type a search.

## Toasts

Toasts are short notes at the bottom right of the main panel. gofi shows at most three at a time, the newest at the bottom. They show over a dialog and the dimmed screen behind it, so they keep their colours. Each slides in from the panel's right edge and slides out when its time is up. With **Motion** off in **Settings › Advanced** (`ui.motion`), toasts appear and leave at once.

| Kind    | Mark | Shows for            |
|---------|------|----------------------|
| Error   | `×`  | Until you dismiss it |
| Warning | `▲`  | 8 seconds            |
| Info    | `i`  | 4 seconds            |

`esc` dismisses every toast, and a click dismisses the one you click. A toast never shows the error itself: the details go to [the log](/files/#logs).

| Toast                                                            | When                                                                                                                           |
|------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------|
| **Could not play** and the track's name, **Details in gofi.log** | A track would not open or stopped with an error. See [When a track will not play](/playback/queue/#when-a-track-will-not-play) |
| **Could not load album**, **Details in gofi.log**                | An album's tracks did not load to play or queue them                                                                           |
| **Audio device unavailable**, **Run gofi doctor**                | gofi lost the audio device, or could not open it                                                                               |
| **ffmpeg not installed**, **Install it, then run gofi doctor**   | A track or station [needs ffmpeg](/playback/output/#formats-that-need-ffmpeg)                                                  |
| **Copied** and what was copied                                   | You copied text from a menu or a dialog. See [Context menus](/tui/mouse/#context-menus)                                        |
| **Navidrome needs sign in**, **Open Sources to sign in**         | A server refused its stored credentials. Sign in again from the [Sources view](/sources/#signing-in-again)                     |
| **Plex not linked**, **Open Sources to sign in**                 | The same for a Plex server                                                                                                     |
| **3 scrobbles queued**, **Sent when Last.fm is reachable**       | Plays wait in the [offline queue](/scrobbling/#the-offline-queue)                                                              |
| **Exported** and the theme's name, with the file's path          | **Export…** in Settings › Appearance saved the theme under the cursor                                                          |
| **Could not export theme**, **Details in gofi.log**              | The export failed                                                                                                              |
| **Saved theme** and the theme's name, with the file's path       | The [theme editor](/themes/#making-a-theme) saved the theme                                                                    |
| **Could not save theme**, **Details in gofi.log**                | The theme editor could not write the theme. The editor keeps your changes                                                      |
| **Theme editor needs 120×28**, **This window is 80×24**          | `n`, `e` or **New theme…** in a window too small for the editor, which the toast names                                         |
| **Finish the theme first**, **Make the window larger**           | A dialog would take the place of a theme editor the small window hides, which holds changes not saved yet                      |
| **Added to stations** and the station's name                     | `a` in the Radio view's [Browse](/tui/radio/#browse) added the station                                                         |
| **Already in stations** and the station's name                   | A station of yours has that name already                                                                                       |
| **Could not add station**, **Details in gofi.log**               | Browse could not add the station                                                                                               |
| **Stations imported**, **9 stations added**                      | [Import M3U/PLS](/tui/radio/#importing-a-playlist) added stations                                                              |
| **Could not remove station**, **Details in gofi.log**            | Removing a station failed                                                                                                      |
| **Added to favorites** and the title and artist                  | `*` marked a [favorite](/playback/favorites/), as in **Reckoner · Radiohead**                                                  |
| **Removed from favorites** and the title and artist              | `*`, or `x` in Favorites, unmarked one                                                                                         |
| **Could not change favorites**, **Details in gofi.log**          | The favorite did not change                                                                                                    |
| **Added to Late Night** and what joined it                       | The [Add to playlist](/tui/library/#add-to-playlist) menu added a track, or an album as in **Mezzanine · 11 tracks**           |
| **Not added**, **Playlists keep no stations**                    | `P` on a station                                                                                                               |
| **Could not add to playlist**, **Details in gofi.log**           | The add did not go through                                                                                                     |
| **Could not change playlist**, **Details in gofi.log**           | Renaming, deleting or editing one of gofi's own playlists failed                                                               |

The sign-in toasts show the server's name, and the scrobble toast shows the service that is unreachable. Seeking a station, or with nothing playing, shows no toast.

Toasts show only in the compact and full layouts. In the mini player they wait, and an error shows once the terminal is large enough again.
