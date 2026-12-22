---
title: Local Folders
description: Music folders, formats, tags, and network shares
weight: 1
---

gofi indexes the audio files in your music folders and watches the folders for changes. Hidden files and folders are skipped.

## Choosing Folders

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `,` and open **Library**.
2. Choose **Add folder…**.

{{< /tab >}}
{{< tab name="Shell" >}}

This replaces the whole list.

```bash
gofi config set local.paths ~/Music /mnt/music
```

{{< /tab >}}
{{< /tabs >}}

With no folders set, gofi uses your system's music folder.

## Formats

| Decoder  | Extensions                                                                                       |
|----------|--------------------------------------------------------------------------------------------------|
| Built in | `.mp3`, `.mp2`, `.mpa`, `.flac`, `.ogg`, `.oga`, `.wav`                                          |
| ffmpeg   | `.m4a`, `.m4b`, `.mp4`, `.aac`, `.opus`, `.webm`, `.mka`, `.wma`, `.aif`, `.aiff`, `.ape`, `.wv` |

A scan skips files that need ffmpeg while it is missing. After you install it, restart gofi and run `gofi local scan`.

## Tags, Covers, and Lyrics

- Albums are grouped by title and album artist.
- Files without an album artist are grouped with the files of the same album in their folder. An album by several artists is listed under `Various Artists`.
- gofi looks for a cover in the album's tracks in order. It uses the picture in a track's tags or an image named `cover`, `folder`, or `front` in the track's folder.
- Lyrics come from the track's tags or from an `.lrc` file with the track's name.

## Updating the Library

gofi scans the folders when it starts. After that, it picks up changes within seconds. You can also start a scan yourself.

```bash
gofi local scan
```

### Network Shares

Network and FUSE mounts do not report changes. gofi checks them every 15 minutes instead. You can change the interval.

```bash
gofi config set local.poll_minutes 60
```

When a share is not mounted, gofi keeps its tracks and rescans once the files are back.

### Turning the Watcher Off

```bash
gofi config set local.watch false
```

gofi then scans only at these times:

- When it starts
- When the folder list changes
- When you run `gofi local scan`

## Searching from the Shell

```bash
gofi local search massive angel
```

This searches your local files alone. No command searches the servers.
