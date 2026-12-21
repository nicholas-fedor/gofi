---
title: History
description: What gofi counts as played, the history it keeps, and clearing it
weight: 8
---

gofi keeps a history of what you played recently, from every source: tracks, podcast episodes and radio stations. It lives in gofi's database and never leaves your machine. [Scrobbling](../../scrobbling/) is separate, with rules of its own.

## What Counts as a Play

The running gofi follows the player and records a play when an entry has been heard:

- for 30 seconds, or to its end when it is shorter than that, within a second
- counting only the time it was heard: never while it is opening, paused or stopped, nor while a station's stream redials after its connection dropped
- once each time it starts, so seeking within it, even back to its start, does not record it again

An entry starts each time it becomes the one playing, when it plays again after a stop, and when repeat one plays it again from its end. A jump back to its first seconds from its last seconds looks the same, so it starts again too. A seek forward adds nothing heard, so skipping to the last minute of a long track does not count it.

A station counts like a track, once each time it starts. A change of its stream's title adds no play. Its play keeps the station's name and the title its stream named when the play counted. A station you played from Browse without adding it counts too, by the name it showed.

## In the TUI

[Recently played](../../tui/library/#recently-played), the second of gofi's own lists in the Playlists view, lists the plays, newest first, with when each started, such as `2 min ago`, `yesterday` or `Sun`, a station's by what its stream said was on air. `enter` plays the tracks from the one under the cursor, or a station's play's station. A play that counts while the list shows joins it at once, and so does `gofi history clear`.

## Listing the History

[`gofi history`](../../../reference/cli-reference/history/) lists the newest 50 plays, newest first, with when each started. `--limit N` lists up to N, and `--limit 0` every play.

```text
2026-10-13 09:01  Groove Salad  Air - Alone in Kyoto             -
2026-10-13 09:00  Angel         Massive Attack        Mezzanine  6:19
```

gofi keeps the newest 10000 plays, and the oldest go as new ones arrive. Each item's play count keeps every play since the history was last cleared. **Most played** in the [Albums view](../../tui/library/#sorting) of your music folders adds up the counts of each album's tracks.

## Clearing the History

[`gofi history clear`](../../../reference/cli-reference/history/clear/) asks `Clear the history of 135 plays? [y/N]` on the terminal, and only `y` or `yes` clears it. `--yes` clears without asking. In a script, with no terminal to answer, `clear` refuses unless you pass `--yes`.

## What a Play Keeps

Each play keeps the source it played from, the reference that source knows it by, the title, artist, album and length gofi showed, when it started and how long it had been heard when it counted. The reference is not an address and contains no credential: a station's play keeps its number among your stations, never its stream's address, and a station you did not add keeps no reference at all. A [private podcast](../../../sources/podcasts/)'s episodes keep no part of the feed's address.

## While gofi Runs

Only the running gofi records plays. While it runs, `gofi history clear` goes through it, so it clears the history as the one writer of its database. `gofi history` reads the database alongside it. With gofi closed, `clear` writes the database itself. See [Remote control](../../remote-control/#commands-that-work-while-gofi-runs).
