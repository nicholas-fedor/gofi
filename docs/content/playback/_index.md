---
title: Playback
description: The queue, shuffle and repeat, seeking, ReplayGain, gapless playback, audio output and playlists
weight: 4
---

gofi keeps one queue and one player. The TUI, the [remote control commands](/remote-control/), the desktop media controls and the scrobblers all work on the same playback state, so a track you queue from the shell shows in the TUI at once.

{{< cards cols="2" >}}
  {{< card link="/playback/queue/" title="The queue" icon="view-list" subtitle="Playing, adding, moving and removing, shuffle, repeat, and what a restart keeps." >}}
  {{< card link="/playback/seeking/" title="Seeking" icon="fast-forward" subtitle="Local files, server songs, podcast episodes and what each format allows." >}}
  {{< card link="/playback/replaygain/" title="ReplayGain" icon="adjustments" subtitle="Track, album and auto gain, the preamp, clipping and the fallback." >}}
  {{< card link="/playback/output/" title="Audio output" icon="volume-up" subtitle="Gapless playback, the sample rate, volume, backends and ffmpeg." >}}
  {{< card link="/playback/playlists/" title="Playlists" icon="collection" subtitle="Your own playlists, mixing any source, and entries whose source is gone." >}}
{{< /cards >}}
