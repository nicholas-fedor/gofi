---
title: Queue View
description: The Queue view, its columns and its keys
weight: 3
---

`5` opens the Queue view, with the cursor on the track that is playing. The panel's title counts the tracks and their length, such as `18 tracks · 1 h 38 min`, with stations counted apart, as in `3 tracks · 17 min · 1 station`. The bottom border reads `played 5 · up next 12`.

The columns are **#**, **Title**, **Artist**, **Album** and **Length**. A `▶` marks the current entry, whose title is in the playing colour, and the entries already played are dimmed. A `*` in the same place marks a [favorite](../../playback/favorites/), except on the current entry, and a queued station is marked when the station is a favorite. A station's length reads `live`. An entry its source found cannot play, such as a removed or private YouTube video, is dimmed and reads `unavailable` in place of its length, and playback passes over it without trying it. An empty queue shows only the column headers.

## Keys

| Key                  | Does                                                                                                   |
|----------------------|--------------------------------------------------------------------------------------------------------|
| `enter`              | Plays the entry under the cursor. The queue does not change                                            |
| `x`                  | Removes the selected entries, or the entry. Removing the current one plays the next                    |
| `J`                  | Moves the entry down one place                                                                         |
| `K`                  | Moves the entry up one place                                                                           |
| `t`                  | Selects the entry, or takes it out of the selection                                                    |
| `shift+↑`, `shift+↓` | Moves and selects every entry from where the selection started                                         |
| `esc`                | Clears the selection                                                                                   |
| `c`                  | Clears every entry except the current one                                                              |
| `S`                  | Shuffles the entries up next once, leaving shuffle mode as it was                                      |
| `*`                  | Marks the selected entries, or the entry, as favorites, or unmarks them                                |
| `P`                  | Opens the [Add to playlist](../library/#add-to-playlist) menu for the selected entries, or the track |

They act without asking for confirmation. The cursor follows an entry you move, and any entry can move, the current one too. `J` and `K` clear the selection, since the places move. A selection keeps to its entries as the queue reshuffles, and `x` removes them in one change. When the current entry is among them, the next entry left plays. The playback keys keep their meaning here: `s` turns shuffle mode on or off, and `n` and `p` skip.

In the full layout from 180 columns, the Up next panel takes the same keys once `tab` has moved the [focus](../keys/#panel-focus) to it, so you can edit the queue from any view. It selects no entries.

The panel's top border has three buttons for the mouse: **⇄ Shuffle** does what `S` does, **↻ Repeat** cycles the repeat mode as `r` does, and **Clear** does what `c` does. They hide when the panel is too narrow.

[The queue](../../playback/queue/) explains how playing, adding, shuffle and repeat change the queue, and [`gofi queue`](../../../reference/cli-reference/queue/) edits it from the shell.
