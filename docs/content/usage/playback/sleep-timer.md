---
title: Sleep Timer
description: Pausing playback after a while, or stopping at the end of the track
weight: 9
---

The sleep timer pauses playback on its own. The running gofi keeps it, so it holds while the TUI is closed or detached from `gofi serve`, and every frontend sees the same timer.

## Setting It

In the TUI, right-click the player's title and pick **Sleep timer…**, which lists the timer's choices in the menu's place: 15, 30 or 45 minutes, an hour, two hours, End of track, and Off while a timer is set. From the command line:

```bash
gofi sleep 30m     # pause in 30 minutes
gofi sleep 45      # pause in 45 minutes
gofi sleep 1h30m   # pause in an hour and a half
gofi sleep end     # stop at the end of the track that plays
gofi sleep off     # turn the timer off
gofi sleep         # show the timer
```

A duration counts from when you set it, and it keeps counting while playback is paused. When it runs out, gofi pauses, as `gofi pause` does. A station's stream disconnects then, as it does on any pause.

`end` stops playback when the track that plays ends, whichever track that is by then. gofi opens nothing to follow it, so nothing of the next track is heard. The queue stays, with the next entry ready, so `gofi play` with no paths or the play key starts it. A station never ends on its own, so with a station playing, `end` waits for the next track you play to end.

Setting a new timer replaces the one that was set. Either kind turns off once it has paused playback.

## Seeing It

While a timer is set, the TUI's title bar shows `☾ 24 min` or `☾ end of track` left of `? help`, or the moon alone where the words do not fit. `gofi sleep` with no argument prints `sleep in 24 min`, `sleep at the end of the track` or `sleep off`. [`gofi status`](../../remote-control/#following-the-state) ends its second line with the same words while a timer is set, and its JSON has a `sleep` object with `atMs`, when the timer runs out in milliseconds since the Unix epoch, or `trackEnd`.
