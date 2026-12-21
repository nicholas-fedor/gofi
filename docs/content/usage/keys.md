---
title: Keys
description: The keys that control playback, lists, and the library
weight: 12
---

The keys are fixed. Press `?` in gofi to see the main ones.

Some views have keys of their own:

- [Queue](../queue/#editing-the-queue)
- [Playlists](../playlists/#editing-playlists)
- [Radio](../sources/radio/)
- [Sources](../sources/#managing-sources)

## Playback

| Key                  | Does                                                                 |
|----------------------|----------------------------------------------------------------------|
| `space`              | Play or pause                                                        |
| `n`                  | Next track                                                           |
| `p`                  | Previous track. Restarts the current track after its first 3 seconds |
| `←`, `→`             | Seek 5 seconds                                                       |
| `shift+←`, `shift+→` | Seek 30 seconds                                                      |
| `+`, `-`             | Volume                                                               |
| `m`                  | Mute                                                                 |
| `s`                  | Shuffle                                                              |
| `r`                  | Repeat off, all, or one                                               |

In the Artists view and in grids, `←` and `→` move the cursor instead. In the Playlists, Radio, and Sources views, `n` adds an item instead.

## Navigation

| Key                | Does                                                         |
|--------------------|--------------------------------------------------------------|
| `1` to `7`         | Switch [views](../tui/#views)                                |
| `/`                | Search                                                       |
| `o`                | Now Playing                                                  |
| `.`                | Show the current track in its album                          |
| `,`                | Settings                                                     |
| `L`                | Newest error in the log                                      |
| `?`                | Help                                                         |
| `tab`, `shift+tab` | Next or previous panel                                       |
| `esc`              | Go back or dismiss messages                                  |
| `q`                | Quit gofi or close the [background service](../service/) TUI |
| `Q`, `ctrl+c`      | Quit gofi and stop playback                                  |

## Lists

| Key              | Does                                    |
|------------------|-----------------------------------------|
| `↑` `↓`, `k` `j` | Move                                    |
| `g`, `G`         | First or last row                       |
| `pgup`, `pgdown` | Move by a page                          |
| `enter`          | Open or play                            |
| `a`              | Add to the queue                        |
| `A`              | Add the whole album, playlist, or artist |
| `*`              | Add or remove a favorite                |
| `P`              | Add to a playlist                       |
| `shift+F10`      | Open the row's menu                     |

## Library

| Key      | Does                         |
|----------|------------------------------|
| `ctrl+s` | Choose the source            |
| `[`, `]` | Previous or next source      |
| `ctrl+o` | Choose the sort order        |
| `f`      | Find in this list            |
| `F`      | Show only favorites          |
| `v`      | Switch between list and grid |
| `ctrl+r` | Refresh                      |

## Selecting Several Tracks

| Key                  | Does                       |
|----------------------|----------------------------|
| `t`                  | Select or deselect a track |
| `shift+↑`, `shift+↓` | Extend the selection       |
| `esc`                | Clear the selection        |

`enter`, `a`, `P`, and `*` then act on every selected track. You can select tracks in albums, playlists, the queue, and the Tracks view.
