---
title: ReplayGain
description: Track, album and auto gain, the preamp, clip prevention and the fallback gain
weight: 3
---

ReplayGain evens out loudness between tracks, from gain values measured when the music was tagged. gofi applies it in its audio engine, so it works the same for local files and for server songs. It is off by default. Every track plays as it is until you turn it on.

## Turning It On

```bash
gofi config set audio.replaygain album
```

| Mode    | Uses                                                                                                                |
|---------|---------------------------------------------------------------------------------------------------------------------|
| `off`   | No gain. The default                                                                                                |
| `track` | Each track's own gain. Every track plays at about the same loudness                                                 |
| `album` | The album's gain. The loud and soft tracks of an album stay as mastered                                             |
| `auto`  | The album gain while the track before or after it in the queue is from the same album, and the track gain otherwise |

`track` falls back to the album gain when a track has only that, and `album` falls back to the track gain. `auto` looks at the neighbours in the order the queue plays, so an album played whole, in order or shuffled, uses its album gain, and a playlist of mixed albums uses track gains.

## Fine Tuning

| Setting                     | Default | Does                                                                                                      |
|-----------------------------|---------|-----------------------------------------------------------------------------------------------------------|
| `audio.replaygain_preamp`   | `0`     | Gain in dB, from -15 to 15, added to every track that has ReplayGain data                                 |
| `audio.replaygain_clip`     | `true`  | Lowers the gain where it would push a track's peak past full scale, using the track's or the album's peak |
| `audio.replaygain_fallback` | `0`     | Gain in dB, from -15 to 15, for tracks without ReplayGain data, in place of the preamp                    |

A negative value needs `--` before it, so that it is not read as a flag:

```bash
gofi config set audio.replaygain_preamp -- -3.5
```

Every ReplayGain setting applies at once, also in a running gofi. The track that is playing glides to its new gain over 50 milliseconds, and the next track starts with it. Each track's gain starts on the exact sample where the track starts, so [gapless](../output/#gapless-playback) albums stay gapless.

## Where the Gain Comes From

| Source              | Read from                                                                                                                                    |
|---------------------|----------------------------------------------------------------------------------------------------------------------------------------------|
| Local files         | `REPLAYGAIN_*` Vorbis comments (FLAC, Ogg, Opus), ID3 `TXXX` frames (MP3) and iTunes-style MP4 tags. Opus `R128_*` gains win over the others |
| Navidrome, Subsonic | The OpenSubsonic `replayGain` track and album gains and peaks                                                                                |
| Jellyfin            | The track's and the album's normalization gain, without peaks                                                                                |
| Plex                | The gain and peak of the track's and the album's audio stream                                                                                |

gofi reads the gain of local files when it [scans](../../../sources/local/) them, so files played by path from outside your music folders have no gain data and play at the fallback gain. [Podcast](../../../sources/podcasts/) episodes have no gain data either. A value out of range, such as a gain beyond 50 dB or a peak of 0, counts as missing.

## Checking the Gain

While ReplayGain is on, the [Now playing view](../../tui/now-playing/) has a ReplayGain row with the gain gofi applies to the current track and where it comes from: `track`, `album` or `fallback`, the gain in dB, and the peak once known, such as `album  −7.1 dB  (peak 0.98)`. `· limited` follows a gain the clip limit lowered.
