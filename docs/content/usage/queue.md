---
title: Queue and Playback
description: The queue, shuffle, repeat, seeking, and the sleep timer
weight: 23
---

## Playing Music

`enter` on a track replaces the queue. What it queues depends on the view:

- Albums and playlists queue the whole list and start at that track.
- The Tracks view queues that track and the ones after it.
- Search queues that track alone.

To add to the queue instead:

- `a` adds the row under the cursor to the end.
- `A` adds the whole album, playlist, or artist.
- **Play next** in the row's menu puts it right after the current track.

### From the Shell

```bash
gofi play ~/Music/Portishead/Dummy
gofi queue add song.flac
```

## Editing the Queue

Press `5` for the Queue view.

| Key      | Command                     | Does                                    |
|----------|-----------------------------|-----------------------------------------|
| `enter`  | `gofi queue jump ID`        | Play the entry                          |
| `x`      | `gofi queue remove ID`      | Remove it                               |
| `J`, `K` | `gofi queue move ID OFFSET` | Move it down or up                      |
| `c`      | `gofi queue clear`          | Remove everything but the current track |
| `S`      | `gofi queue reshuffle`      | Shuffle the upcoming tracks once        |

`gofi queue` lists the entries with their IDs.

gofi restores the queue and your position when it starts. Press `space` to continue.

## Shuffle and Repeat

`s` turns shuffle on or off. Turning it off restores the original order.

`r` cycles through three repeat modes:

- **Off** stops at the end of the queue.
- **All** starts the queue again.
- **One** repeats the current track.

## Seeking

Press `←` or `→` to seek 5 seconds. Hold `shift` to seek 30 seconds. You can also click or drag the progress bar.

From the shell, give a position or an offset.

```bash
gofi seek 1:30
gofi seek +10s
gofi seek -- -15s
```

A negative number needs `--` before it.

You can seek in local files, YouTube, and SoundCloud. You cannot seek in radio. Servers and podcasts depend on the format:

| Format                                                      | Navidrome, Subsonic                        | Jellyfin | Plex, podcasts |
|-------------------------------------------------------------|--------------------------------------------|----------|----------------|
| MP3, MP2, WAV, WebM, fragmented MP4, FLAC with a seek table | Yes                                        | Yes      | Yes            |
| Other formats                                               | When the server supports `transcodeOffset` | Yes      | No             |

## Sleep Timer

Right-click the player's title and choose **Sleep timer…**. You can also use the shell.

```bash
gofi sleep 30m
gofi sleep end
gofi sleep off
```

`end` stops after the current track.

## When a Track Fails

gofi skips to the next track. It stops after five failures in a row. Press `L` to see the reason in the log.
