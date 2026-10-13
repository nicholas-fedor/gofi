---
title: History
description: What gofi counts as played, the history it keeps, and clearing it
weight: 7
---

gofi keeps a history of what you played recently, from every source: tracks, podcast episodes and radio stations. It lives in gofi's database and never leaves your machine. [Scrobbling](/scrobbling/) is separate, with rules of its own.

## What counts as a play

The running gofi follows the player and records a play when an entry has been heard:

- for 30 seconds, or to its end when it is shorter than that, within a second
- counting only the time it was heard: never while it is opening, paused or stopped, nor while a station's stream redials after its connection dropped
- once each time it starts, so seeking within it, even back to its start, does not record it again

An entry starts each time it becomes the one playing, when it plays again after a stop, and when repeat one plays it again from its end. A jump back to its first seconds from its last seconds looks the same, so it starts again too. A seek forward adds nothing heard, so skipping to the last minute of a long track does not count it.

A station counts like a track, once each time it starts, however often its stream's title changes. Its play keeps the station's name and the title its stream named when the play counted. A station you played from Browse without adding it counts too, by the name it showed.

## Listing the history

[`gofi history`](/cli-reference/history/) lists the newest 50 plays, newest first, with when each started. `--limit N` lists up to N, and `--limit 0` every play.

```text
2026-10-13 09:01  Groove Salad  Air - Alone in Kyoto             -
2026-10-13 09:00  Angel         Massive Attack        Mezzanine  6:19
```

gofi keeps the newest 10000 plays, and the oldest go as new ones arrive.

## Clearing the history

[`gofi history clear`](/cli-reference/history/clear/) asks `Clear the history of 135 plays? [y/N]` on the terminal, and only `y` or `yes` clears it. `--yes` clears without asking. In a script, with no terminal to answer, `clear` refuses unless you pass `--yes`.

## What a play keeps

Each play keeps the source it played from, the reference that source knows it by, the title, artist, album and length gofi showed, when it started and how long it had been heard when it counted. The reference is never an address and never holds a credential: a station's play keeps its number among your stations, never its stream's address, and a station you did not add keeps no reference at all. A [private podcast](/sources/podcasts/)'s episodes keep no part of the feed's address.

## While gofi runs

Only the running gofi records plays. While it runs, `gofi history clear` goes through it, so it clears the history as the one writer of its database. `gofi history` reads the database alongside it. With gofi closed, `clear` writes the database itself. See [Remote control](/remote-control/#commands-that-work-while-gofi-runs).
