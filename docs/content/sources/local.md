---
title: Local Folders
description: Index your music folders, update the library with the watcher and timed checks, and handle network shares that are not mounted
weight: 1
---

gofi indexes the audio files in your music folders into its database, with their tags. The library then opens at once and searches are fast. While gofi runs, it watches the folders and picks up what you add, change or remove.

## Formats

| Plays          | Extensions                                                                                       |
|----------------|--------------------------------------------------------------------------------------------------|
| Natively       | `.mp3`, `.mp2` and `.mpa` (MPEG audio), `.flac`, `.ogg` and `.oga` (Ogg Vorbis), `.wav`          |
| Through ffmpeg | `.m4a`, `.m4b`, `.mp4`, `.aac`, `.opus`, `.webm`, `.mka`, `.wma`, `.aif`, `.aiff`, `.ape`, `.wv` |

gofi goes by the file's extension, whatever its case, and skips every other file. Without [ffmpeg](../../usage/playback/output/#formats-that-need-ffmpeg), the scan skips the files that need it without counting them as failed.

gofi reads the title, artist, album artist, album, genre, year, track and disc numbers, and [ReplayGain](../../usage/playback/replaygain/) from FLAC, Ogg and MP4 tags and from ID3v2. A file without a title tag is listed under its file name, and other empty tags are left empty. Albums are grouped by album artist, or the artist when there is none, and album title.

A cover comes from the picture in the tags of the album's first track, or else from an image named `cover`, `folder` or `front` in that track's folder, as `.jpg`, `.jpeg`, `.png`, `.webp` or `.gif`.

Lyrics come from an `.lrc` file beside the track with the same name, or from the lyrics in its tags. See [Lyrics](../../usage/tui/now-playing/#lyrics).

## Choosing the Folders

The first run's Welcome screen offers your system's music folder, and **+ add folder** adds more. From the shell, set the list, which replaces the folders you had:

```bash
gofi config set local.paths ~/Music /mnt/music
gofi config get local.paths
```

`~` and relative paths are made absolute when you set them. A running gofi takes the change and rescans the folders a couple of seconds later. A closed one rescans them when it next starts.

## Scanning

```console
$ gofi local scan
0 tracks in 1ms: 0 added, 0 updated, 0 removed, 0 failed
```

`gofi local scan` indexes the folders in `local.paths`, or your system's music folder when the list is empty. It works whether gofi runs or not: while gofi runs, the running gofi scans, and its Local card shows the progress. A scan reads only the files whose size or modification time changed, and removes the tracks whose files are gone. It prints its progress while it works, then a summary with any folder it could not find and the first errors, and exits with status 0 even when some files failed.

gofi skips hidden files and folders, those whose names start with a dot.

To search the index from the shell:

```bash
gofi local search massive angel
```

It prints up to 50 tracks as `Artist - Title (Album)  6:19`, closest matches first. Each word matches the start of a word in the title, artist, album, album artist or genre, ignoring case and accents, so `bjork` finds Björk. [Search](../../usage/tui/search/) in the TUI searches every source.

## Updating the Library

While gofi runs, it rescans the folders in `local.paths` once it starts, then updates the library as they change. With the list empty, it does the same for your system's music folder, the one `gofi local scan` indexes then.

| Folder                                                       | gofi                                                                  | The Local card reads           |
|--------------------------------------------------------------|-----------------------------------------------------------------------|--------------------------------|
| On a local disk                                              | Watches it, and rescans what changed 2 seconds after the changes stop | `watching for changes`         |
| On NFS, SMB or CIFS, or a FUSE mount such as sshfs or rclone | Checks it on a timer, every `local.poll_minutes`                      | `checking every 15 min`        |
| Not there, or empty while gofi holds its tracks              | Keeps its tracks, and checks it on the timer                          | `folder missing · tracks kept` |

A network share raises no events for changes made on other machines, so gofi checks it every 15 minutes instead, or as often as `local.poll_minutes` says, from 1 to 1440. gofi tells these file systems apart on Linux. Elsewhere it watches every folder.

When the system's limit on watches runs out, which on Linux is `fs.inotify.max_user_watches`, gofi checks the music folders on the timer too, and logs it once.

### Shares That Are Not Mounted

A music folder that is missing, or that is empty while gofi holds its tracks, as the mount point of a share that is not mounted is, keeps its tracks rather than losing them. The Local card reads `folder missing · tracks kept`, and gofi checks the folder on the timer. Once it holds files again, gofi watches or checks it as its file system allows, and rescans it. This needs `local.watch` on.

### Turning the Watcher Off

```bash
gofi config set local.watch false
```

gofi then rescans the folders only when it starts, when `local.paths` changes, and when you run `gofi local scan`. Both settings apply at once, also in a running gofi.
