---
title: The Queue
description: Playing, adding, moving and removing tracks, shuffle and repeat, failed plays, and what a restart keeps
weight: 1
---

Everything gofi plays goes through the queue: local tracks, server songs, radio stations and podcast episodes alike. The TUI's [Queue view](../../tui/queue/) (`5`) shows it, and [`gofi queue`](../../../reference/cli-reference/queue/) lists and edits it from the shell.

## Playing Something

Playing replaces the queue and starts the track you chose:

| Where                                  | `enter` plays                                                                        |
|----------------------------------------|--------------------------------------------------------------------------------------|
| Album detail, Artists track column     | The whole album, from the track under the cursor                                     |
| Artists album column                   | The album, from its first track                                                      |
| Albums list or grid                    | Nothing: `enter` opens the album's detail view                                       |
| Tracks view                            | The track under the cursor, followed by the loaded tracks after it, up to 100 in all |
| Search results                         | A track on its own, or an album whole                                                |
| Radio view                             | The station                                                                          |
| Queue view, Up next panel, mini player | The entry under the cursor. The queue does not change                                |

With shuffle off, the queue keeps its order and the entries before the chosen track count as already played. With shuffle on, the chosen track plays first and the rest follow in a shuffled order.

A track that takes a moment to open, such as a YouTube video or a song on a slow server, shows `◐ loading` in place of the elapsed time until it plays. The keys keep working meanwhile, and skipping or playing something else drops the open.

From the shell, `gofi play` replaces the queue with files and folders, or with [YouTube links](../../../sources/youtube/#what-plays):

```bash
gofi play ~/Music/Massive\ Attack/Mezzanine
gofi play song.flac other.mp3
gofi play https://youtu.be/dQw4w9WgXcQ
gofi play
```

A folder becomes every audio file under it, in name order, counting subfolders. A file you name is always taken. Files in your [music folders](../../../sources/local/) play with their tags and ReplayGain data, and any other file plays under its file name. Links and files cannot be mixed in one command. With no paths or links, `gofi play` resumes, as `gofi resume` does.

[`gofi radio play`](../../../reference/cli-reference/radio/play/) replaces the queue with a station, and [`gofi podcast play`](../../../sources/podcasts/#playing-an-episode) with one podcast episode, which starts where it stopped.

## Adding to the Queue

`a` adds what the cursor is on to the end of the queue without interrupting what plays: a track in the album detail, Artists and Tracks views, a whole album in the Albums view, or a station in the Radio view. `A` adds the album the cursor is in, or every album of the artist under the cursor in the Artists view. With shuffle on, the new entries are shuffled among themselves.

**Play next**, in a track's [context menu](../../tui/mouse/#context-menus), queues the track right after what plays instead, ahead of the rest of the queue. It keeps that place with shuffle on too, and an album's Play next in the Artists view keeps the album's track order. Turning shuffle off later returns those tracks to the order they were added in, at the end.

```bash
gofi queue add ~/Music/Portishead/Dummy
```

## Editing the Queue

In the [Queue view](../../tui/queue/), in the Up next panel once it has the [focus](../../tui/keys/#panel-focus), or with the matching `gofi queue` command:

| Key      | Command                                                   | Does                                                                                                                               |
|----------|-----------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------|
| `enter`  | [`gofi queue jump ID`](../../../reference/cli-reference/queue/jump/)        | Plays the entry, even while paused. The queue does not change                                                                      |
| `x`      | [`gofi queue remove ID`](../../../reference/cli-reference/queue/remove/)    | Removes the entry. Removing the current one plays the next, or stops at the end                                                    |
| `J`, `K` | [`gofi queue move ID OFFSET`](../../../reference/cli-reference/queue/move/) | Moves the entry down or up one place. The command moves it by OFFSET places, stopping at either end |
| `c`      | [`gofi queue clear`](../../../reference/cli-reference/queue/clear/)         | Removes every entry except the current one                                                                                         |
| `S`      | [`gofi queue reshuffle`](../../../reference/cli-reference/queue/reshuffle/) | Shuffles the entries after the current one once, with shuffle on or off                                                            |

`gofi queue` lists the entries in play order, one per line, with a `▶` beside the current one, its ID, its title, artist and album, and its length, or `live` for a station, as in:

```text
   9  Angel · Massive Attack · Mezzanine  6:19
▶ 10  untitled  1:02:05
```

An empty queue prints `the queue is empty`. The IDs stay with their entries while the queue is reordered, so a script can list the queue and then jump to, move or remove an entry by its ID. They are numbered afresh each time gofi starts.

## Shuffle

`s` in the TUI, or `gofi shuffle on|off`, turns shuffle on or off. `gofi shuffle` with no argument flips it.

- Turning shuffle on shuffles the whole queue, with the current track moved to the front, so it keeps playing.
- Turning it off returns the queue to the order the tracks were added in, and the current track keeps playing at its place in that order.
- `S` in the Queue view, or `gofi queue reshuffle`, shuffles only what is up next, once, and leaves the shuffle mode as it was.

## Repeat

`r` in the TUI cycles through the repeat modes: off, all and one. `gofi repeat off|all|one` sets one.

| Mode  | At the end of the queue                   | `n` and `p`                                               |
|-------|-------------------------------------------|-----------------------------------------------------------|
| `off` | Playback stops                            | `n` on the last entry stops, `p` on the first restarts it |
| `all` | Playback wraps to the first entry         | Wrap around at either end                                 |
| `one` | The same track plays again, without a gap | Move to the next or previous entry, wrapping like `all`   |

When the queue runs out with repeat off, playback stops, and resuming starts again from the first entry.

## Next and Previous

`n` and `p` in the TUI, or `gofi next` and `gofi prev`, skip forward and back. Previous restarts the current track once it has played for more than 3 seconds, or when there is nothing before it. Within the first 3 seconds it goes back one entry. A station cannot restart. The TUI dims the previous control while a station plays.

## When a Track Will Not Play

When the track you chose cannot be opened, such as a song on a server that has gone away or a file that was deleted, gofi stops what was playing and tries the next entries one after another. It gives up after 5 failures in a row, at the end of the queue, or once it comes back round to the track you chose, and leaves that track current, so resuming tries it again.

The TUI shows a **Could not play** toast with the track's title and what went wrong, such as **Server name not found**. `L` opens the failure's entry in [Settings › Log](../../tui/settings/#log). The failures **Audio device unavailable** and **ffmpeg not installed** have toasts of their own. `gofi status` adds a line that starts with `error` and names each track that failed, such as `open "Dead Air":` followed by the reason. `gofi play` waits until what it played opens, and prints the failure when nothing does.

## What a Restart Keeps

gofi saves the queue, its order, the current entry and position, the volume, and the repeat and shuffle modes as they change. Position changes alone are saved at most every 5 seconds. A crash loses at most 5 seconds of position.

The next start restores the queue with playback stopped, at the saved track and position. `space` or `gofi resume` carries on from there, and a server song reopens partway through. A station, or a file whose length is unknown, cannot start partway, so resuming plays it from the start.

The volume comes back as it was. A gofi closed while muted starts unmuted, at the volume the mute kept.
