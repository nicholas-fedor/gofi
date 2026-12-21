---
title: First Run
description: The Welcome screen, your music folders, servers and theme, and playing your first track
weight: 3
---

Start gofi in a terminal of at least 80×24:

```bash
gofi
```

## The Welcome Screen

The first time, while gofi has no music folders and no servers, it opens **Welcome to gofi**:

1. **Music folders**. The first field holds your system's music folder, such as `~/Music`, and gofi counts the audio files in it, as in `8,412 audio files found`, or says `Folder not found`. Edit the path, or add more folders with **+ add folder**.
2. **Servers (optional)**. **+ Jellyfin**, **+ Navidrome**, **+ Plex** and **+ Radio** open the dialogs that add a [Jellyfin server](../../sources/jellyfin/), a [Navidrome or Subsonic server](../../sources/subsonic/), a [Plex server](../../sources/plex/) or a [radio station](../../sources/radio/). What you add here is kept, whether you then choose Start or Skip.
3. **Theme**. The picker steps through the theme families with `←` and `→`, and **Auto**, **Dark** and **Light** choose the variant. The screen repaints as you choose.

`tab` and `↓` move to the next control, `shift+tab` and `↑` to the one before, and `enter` presses the control in focus.

- **Start ▸** saves the folders as your music folders and scans them, keeps the theme, and opens the library.
- **Skip**, or `esc`, puts back the theme you started with and goes straight to the library.

Either way, the Welcome screen does not show again. To see it once more, remove your folders and servers and run `gofi config set ui.first_run true`. Everything it sets can also be changed later: [music folders](../../sources/local/#choosing-the-folders), [servers](../../sources/), [stations](../../sources/radio/) and the [theme](../../usage/themes/).

## Your First Track

gofi opens in the [Albums view](../../usage/tui/library/#albums), browsing your music folders.

| Key        | Does                                              |
|------------|---------------------------------------------------|
| `↑` `↓`    | Move to an album                                  |
| `enter`    | Open it                                           |
| `enter`    | On a track, play the album from that track        |
| `space`    | Pause or play                                     |
| `n`, `p`   | Next or previous track                            |
| `esc`      | Back to the albums                                |
| `1` to `7` | Artists, Albums, Tracks, Playlists, Queue, Radio and Sources |
| `/`        | Search every source                               |
| `?`        | The main keys                                     |
| `q`        | Quit, or close the TUI of the background service  |

When you quit, gofi keeps the queue and where you were. The next start has the same track ready at the same place, and `space` carries on. [The TUI](../../usage/tui/) has the rest.

## Adding Sources From the Shell

Servers and stations can be added later from the shell, while gofi is closed:

```bash
gofi source add subsonic home https://music.example.com --user you
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
gofi source add plex den
gofi radio add "Groove Salad" https://ice.somafm.com/groovesalad-128-mp3
```

`gofi radio add` also works while gofi runs, and [`gofi radio search`](../../sources/radio/#finding-stations-on-radio-browserinfo) finds stations to add on radio-browser.info. In the TUI, `n` in the [Sources view](../../sources/#the-sources-view) opens the add source menu at any time, for a Jellyfin, Navidrome or other Subsonic, or Plex server, or for YouTube or SoundCloud, and the [Radio view](../../usage/tui/radio/) adds, imports and browses for stations.

To follow a podcast, run [`gofi podcast add`](../../sources/podcasts/) with its feed's address, whether gofi runs or not.
