---
title: Remote Control
description: Control gofi from the shell and read its state as JSON
weight: 49
---

These commands control the running gofi. Use them in scripts or bind them to keys in your window manager.

| Command                          | Does                                                     |
|----------------------------------|----------------------------------------------------------|
| `gofi play [PATH...\|LINK...]`   | Play files, folders, or YouTube links. Resume without any |
| `gofi pause`, `resume`, `toggle` | Pause or resume                                          |
| `gofi stop`                      | Stop and keep the queue                                  |
| `gofi next`, `prev`              | Skip forward or back                                     |
| `gofi seek 1:30`                 | Seek to a position or by an offset like `+10s`           |
| `gofi volume 70`                 | Set the volume or change it by an offset like `+5`       |
| `gofi repeat off\|all\|one`      | Set the repeat mode                                      |
| `gofi shuffle [on\|off]`         | Turn shuffle on or off                                   |
| `gofi sleep 30m`                 | Set the [sleep timer](../queue/#sleep-timer)             |
| `gofi queue`                     | List or [edit the queue](../queue/#editing-the-queue)    |
| `gofi radio play NAME`           | Play a station                                           |
| `gofi podcast play NAME`         | Play a podcast episode                                   |
| `gofi playlist play NAME`        | Play a playlist                                          |
| `gofi quit`                      | Stop the background service                              |

See the [CLI reference](../cli-reference/) for the flags.

## Status

```console
$ gofi status
playing  Angel · Massive Attack · Mezzanine
0:30 / 6:19 · volume 50% · repeat off · shuffle off
```

- `--follow` prints each change. It waits for gofi to start and reconnects after a restart.
- `--json` prints one JSON object per line.

With [jq](https://jqlang.org), this prints the current title.

```bash
gofi status --follow --json |
  jq -r --unbuffered '.entry.title // .status'
```

### JSON Fields

| Field          | Type    | Contains                                                             |
|----------------|---------|----------------------------------------------------------------------|
| `status`       | string  | `playing`, `paused`, or `stopped`. `offline` when gofi is not running |
| `entry`        | object  | The current track                                                    |
| `positionMs`   | number  | Position in milliseconds                                             |
| `durationMs`   | number  | Length in milliseconds. 0 when unknown                               |
| `volume`       | number  | 0 to 1                                                               |
| `muted`        | boolean | Whether the output is muted                                          |
| `repeat`       | string  | `off`, `all`, or `one`                                                |
| `shuffle`      | boolean | Whether shuffle is on                                                |
| `loading`      | boolean | Whether the track is still opening                                   |
| `queueLength`  | number  | Number of entries in the queue                                       |
| `current`      | number  | ID of the current entry. 0 when there is none                        |
| `streamTitle`  | string  | The song a radio station reports                                     |
| `streamArt`    | string  | Link to the art a radio station reports                              |
| `sleep`        | object  | The sleep timer as `atMs` or `trackEnd`                              |
| `error`        | string  | Why the last play failed                                             |
| `version`      | number  | Increases with every change                                          |
| `queueVersion` | number  | Changes when the queue does                                          |

`entry` contains `id`, `source`, `title`, `artist`, `album`, `year`, and `durationMs`.

gofi leaves out `entry`, `streamTitle`, `streamArt`, `sleep`, `error`, `muted`, and `loading` when they do not apply.

## Commands That Need gofi Closed

These commands handle credentials and do not run while gofi is open:

- `gofi source add`, `edit`, and `remove`
- `gofi source test` for SoundCloud
- `gofi scrobble` logins and `logout`
- `gofi auth init`
- `gofi podcast add` for private feeds

The TUI can add, edit, and remove sources and link scrobbling services while gofi runs.
