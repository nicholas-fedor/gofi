---
title: The TUI
description: gofi's layouts, views, mouse controls, and cover art
weight: 11
---

Run `gofi` to open the terminal interface.

## Views

| Key | View        | Shows                                    |
|-----|-------------|------------------------------------------|
| `1` | Artists     | Artists with their albums and tracks     |
| `2` | Albums      | Albums as a list or a grid of covers     |
| `3` | Tracks      | Every track of the source                |
| `4` | Playlists   | Your playlists and those of your sources |
| `5` | Queue       | Past, current, and upcoming tracks       |
| `6` | Radio       | Your stations                            |
| `7` | Sources     | Your music folders and servers           |
| `/` | Search      | Results from every source                |
| `o` | Now Playing | Details and lyrics of the current track  |
| `,` | Settings    | Settings and the log                     |

## Layouts

The layout follows the size of the terminal:

| Size             | Layout                                            |
|------------------|---------------------------------------------------|
| 180×28 or larger | Full with a panel for upcoming tracks             |
| 120×28 or larger | Full with a sidebar                               |
| 80×24 or larger  | Compact with tabs                                 |
| 30×5 or larger   | Mini player. It adds the queue when there is room |

In the full layout, `tab` moves between the panels. The mini player takes only the playback keys and the queue.

## Mouse

| Action                 | Does                                                       |
|------------------------|------------------------------------------------------------|
| Click                  | Select a row or press a button                             |
| Double-click           | Open or play                                               |
| Right-click            | Open a menu                                                |
| Middle-click           | Add a row to the queue. Play or pause on the player        |
| Wheel                  | Scroll. Changes the volume or position over their controls |
| Click the progress bar | Seek                                                       |
| Click the track length | Switch to the time left                                    |
| Click a column title   | Sort by it. Click again to reverse the order               |
| `ctrl`+click           | Add a track to the selection                               |
| `shift`+click          | Select a range                                             |

Kitty, WezTerm, and Ghostty use `shift`+click for their own text selection. In Ghostty, set `mouse-shift-capture = true` to pass it to gofi.

This turns the mouse off in gofi after a restart.

```bash
gofi config set ui.mouse false
```

## Now Playing and Lyrics

Press `o` to show the current track. `v` switches between its details and its lyrics.

Lyrics come from your [local files](../sources/local/#tags-covers-and-lyrics) or the track's server. YouTube, SoundCloud, radio, and podcasts have none.

## Cover Art

gofi draws covers with the best method your terminal supports:

| Terminal                                                     | Method         |
|--------------------------------------------------------------|----------------|
| Terminals with Kitty placeholders, such as kitty and Ghostty | Kitty graphics |
| iTerm2                                                       | iTerm2 images  |
| Terminals with Sixel, such as Konsole, WezTerm, and VS Code  | Sixel          |
| Others, zellij, GNU screen                                   | Half blocks    |

- In tmux, add `set -g allow-passthrough on` to its configuration.
- In VS Code, turn on `terminal.integrated.enableImages`.
- With the Terminal theme or only 16 colours, gofi shows a placeholder.

To choose a method yourself, set `ui.cover_art` to `kitty`, `sixel`, or `blocks`.

## Errors

A message in the corner says what went wrong. Press `L` to see the details in the log. Press `esc` to dismiss the message.
