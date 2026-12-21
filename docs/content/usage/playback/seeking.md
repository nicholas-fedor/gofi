---
title: Seeking
description: Seeking in local files, server songs, podcast episodes, YouTube and SoundCloud, and what each source and format allows
weight: 2
---

## How to Seek

- `←` and `→` in the TUI seek back and forward 5 seconds, and `shift+←` and `shift+→` 30 seconds. A seek never goes before the start of the track.
- With the mouse, click or drag along the progress bar.
- From the shell, [`gofi seek`](../../../reference/cli-reference/seek/) takes a position or an offset:

```bash
gofi seek 1:30
gofi seek 90
gofi seek 1m30s
gofi seek +10s
gofi seek -- -0:15
```

A position is whole seconds, `m:ss` or `h:mm:ss`, or a duration such as `1m30s` or `500ms`. A leading `+` or `-` moves from the current position. A negative offset needs `--` before it, so that it is not read as a flag. A seek past the end of the track stops at its end.

## Local Files

MP3, MP2, FLAC, Ogg Vorbis and WAV files seek at once, as long as gofi knows the track's length. An MP3 or MP2 file seeks to the exact sample, and the audio from there is what playing it from the start gives. The formats gofi plays through ffmpeg seek too, when ffmpeg reports the file's duration. gofi then restarts ffmpeg at the new position.

## Server Songs

A song from a server arrives as a stream, so gofi seeks by opening the song again at the new position, in the background, while the progress bar already shows the target. When you seek several times in quick succession, only the last one is carried out. gofi swaps the new stream in at an audio frame boundary and drops the audio before the target. The seek then starts exactly at the target.

How gofi opens a song partway through depends on the server and on the file:

| Source              | WAV, FLAC with a seek table, MP3, MP2, WebM, fragmented MP4 | Other formats                                                                                                   |
|---------------------|-------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------|
| Navidrome, Subsonic | Byte ranges of the original file                            | Transcoded to MP3 at 320 kbps from the seek position, when the server supports OpenSubsonic's `transcodeOffset` |
| Jellyfin            | Byte ranges of the original file                            | Transcoded to MP3 at 320 kbps from the seek position                                                            |
| Plex                | Byte ranges of the original file                            | Not seekable                                                                                                    |

- **WAV** files seek exactly. **FLAC** files need a SEEKTABLE block. **MP3** files use their Xing table of contents, or their constant bitrate, and **MP2** files their bitrate. Both land within a frame or two of the target before gofi trims to the exact spot. An MPEG audio frame needs data from the frames before it, so gofi opens the file a few frames before the target, and the audio at the target sounds as it does when the song plays from its start.
- **WebM** and **fragmented MP4** files open at the last cluster or fragment their index names before the target, and ffmpeg decodes from there.
- **Ogg Vorbis**, a plain **MP4** or **M4A** that is not fragmented, and the other formats gofi plays through ffmpeg cannot be opened partway by byte ranges, so they take the transcoding route, or cannot seek on Plex.
- A Subsonic server without `transcodeOffset` cannot start those other formats partway through.
- A server that does not answer byte range requests cannot seek its songs at all.

When a seek is not possible, the TUI leaves the position where it was, and `gofi seek` prints `gofi: seek: track is not seekable`.

Jellyfin streams FLAC, MP3, WAV and Ogg Vorbis as they are. While ffmpeg is installed, it also streams ALAC, AAC, AIFF, Monkey's Audio, WavPack and other Ogg codecs as they are. It transcodes any other format to MP3 at 320 kbps for playback too. Navidrome and other Subsonic servers, and Plex, send the original file.

## Podcasts

A [podcast](../../../sources/podcasts/) episode seeks by byte ranges of its file, as a Plex song does: WAV, FLAC with a seek table, MP3, WebM and fragmented MP4 episodes seek, from a host that answers byte range requests, and other formats cannot seek. An episode resumes where it stopped the same way, whichever way it starts. See [How far you played](../../../sources/podcasts/#how-far-you-played).

## YouTube and SoundCloud

A [YouTube](../../../sources/youtube/#what-plays) video seeks through its file's index and asks for the range from the new position. A live stream, or audio YouTube refuses to gofi, plays through yt-dlp's own download, where a seek decodes from the start up to the new position. A [SoundCloud](../../../sources/soundcloud/#what-plays) track opens its stream again at the segment that holds the new position.

## Radio

A station is live, so it cannot seek, an HLS station included. The seek keys and the progress bar do nothing while a station plays, and `gofi seek` prints `gofi: seek: track is not seekable`.
