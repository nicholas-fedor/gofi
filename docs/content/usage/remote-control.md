---
title: Remote Control
description: Control the running gofi from the shell, follow its state as JSON, and know which commands work while it runs
weight: 7
---

The running gofi listens on a socket, and most `gofi` commands are clients of it. Bind them to keys in your window manager, call them from scripts, or follow the player's state from a status bar.

## Playback Commands

These commands control the running gofi, and need one to be running:

| Command                                                                                                                 | Does                                                                                                              |
|-------------------------------------------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------|
| [`gofi play [PATH...\|LINK...]`](../../reference/cli-reference/play/) | Plays files and folders, or YouTube links, replacing the queue, or resumes with neither |
| [`gofi pause`](../../reference/cli-reference/pause/), [`gofi resume`](../../reference/cli-reference/resume/), [`gofi toggle`](../../reference/cli-reference/toggle/) | Pauses, resumes, or flips between the two                                                                         |
| [`gofi stop`](../../reference/cli-reference/stop/)                                                                                     | Stops playback and keeps the queue                                                                                |
| [`gofi next`](../../reference/cli-reference/next/), [`gofi prev`](../../reference/cli-reference/prev/)                                                | Skips forward, or restarts the track or goes back one                                                             |
| [`gofi seek POSITION`](../../reference/cli-reference/seek/)                                                                            | Seeks to a position such as `1:30`, or by an offset such as `+10s`                                                |
| [`gofi volume LEVEL`](../../reference/cli-reference/volume/)                                                                           | Sets the volume in percent, or changes it by an offset such as `+5`                                               |
| [`gofi repeat off\|all\|one`](../../reference/cli-reference/repeat/)                                                                   | Sets the repeat mode                                                                                              |
| [`gofi shuffle [on\|off]`](../../reference/cli-reference/shuffle/)                                                                     | Turns shuffle on or off, or flips it                                                                              |
| [`gofi sleep [DURATION\|end\|off]`](../../reference/cli-reference/sleep/)                                                              | Pauses after a while, such as `30m`, or stops at the end of the track, or shows when                              |
| [`gofi status`](../../reference/cli-reference/status/)                                                                                 | Shows what is playing, once or as it changes                                                                      |
| [`gofi queue`](../../reference/cli-reference/queue/)                                                                                   | Lists the queue, and `add`, `remove`, `jump`, `move`, `clear` and `reshuffle` edit it                             |
| [`gofi radio play NAME`](../../reference/cli-reference/radio/play/)                                                                    | Plays a saved station                                                                                             |
| [`gofi podcast play NAME [EPISODE]`](../../reference/cli-reference/podcast/play/)                                                      | Plays a [podcast](../../sources/podcasts/) episode from where it stopped                                               |
| [`gofi playlist play NAME`](../../reference/cli-reference/playlist/play/)                                                              | Plays one of your [playlists](../playback/playlists/), with `--shuffle` to shuffle it                               |
| [`gofi quit`](../../reference/cli-reference/quit/)                                                                                     | Stops [`gofi serve`](../desktop/#background-service). A gofi that runs its own TUI refuses, since that TUI quits it |

On success they print nothing, except `status`, `queue` and `sleep` with no argument, which print what they show, `podcast play`, which prints the episode it plays, and `playlist play`, which prints the playlist and counts its tracks. With no gofi running, each prints `gofi: gofi is not running` and exits with status 1. They never start gofi themselves.

A negative offset needs `--` before it, so that it is not read as a flag:

```bash
gofi seek -- -15s
gofi volume -- -10
```

[The queue](../playback/queue/) and [Seeking](../playback/seeking/) explain what each command does in detail.

## Following the State

`gofi status` prints the state once, as in:

```text
playing  Angel · Massive Attack · Mezzanine
0:30 / 6:19 · volume 50% · repeat off · shuffle off
```

The first line is the status and the track, or `nothing queued`. The second line ends with `sleep in 24 min` or `sleep at the end of the track` while a [sleep timer](../playback/sleep-timer/) is set. The status reads `loading` while the track opens, as a YouTube video or a song on a slow server can take a few seconds to. A station shows the song it names and the station. An `error` line follows when a track failed to play.

`--follow` keeps printing the state as it changes, and `--json` prints it as JSON, one object per line. Together they suit a status bar or a script:

```bash
gofi status --follow --json
```

`--follow` waits for gofi when it is not running, and reconnects when gofi restarts. While gofi is away it prints an `offline` state once. This is the output with no gofi running:

```console
$ gofi status --follow --json
{"status":"offline","repeat":"","version":0,"queueVersion":0,"current":0,"positionMs":0,"durationMs":0,"queueLength":0,"volume":0,"shuffle":false}
```

It runs until you interrupt it, and then exits with status 0. A change of position alone, as while a track plays, goes out at most once a second.

### The JSON State

| Key            | Type    | Meaning                                                                                                 |
|----------------|---------|---------------------------------------------------------------------------------------------------------|
| `status`       | string  | `playing`, `paused` or `stopped`, or `offline` from `--follow` while gofi is not running                |
| `repeat`       | string  | `off`, `all` or `one`                                                                                   |
| `error`        | string  | Why the last play failed. Left out when there is none                                                   |
| `streamTitle`  | string  | The song a radio station names. Left out when there is none                                             |
| `streamArt`    | string  | The link to the art a radio station names with its song. Left out when there is none                    |
| `entry`        | object  | The current entry. Left out when there is none                                                          |
| `sleep`        | object  | The [sleep timer](../playback/sleep-timer/), with `atMs` or `trackEnd`. Left out while no timer is set    |
| `version`      | number  | Counts up with every change of state                                                                    |
| `queueVersion` | number  | Changes whenever the queue's entries or their order do                                                  |
| `current`      | number  | The ID of the current entry, or 0 for none                                                              |
| `positionMs`   | number  | The position in milliseconds                                                                            |
| `durationMs`   | number  | The current track's length in milliseconds, or 0 when unknown                                           |
| `queueLength`  | number  | How many entries the queue holds. [`gofi queue`](../../reference/cli-reference/queue/) lists them                      |
| `volume`       | number  | The volume, from 0 to 1                                                                                 |
| `shuffle`      | boolean | Whether shuffle is on                                                                                   |
| `muted`        | boolean | `true` while the output is muted, and `volume` then holds the level the mute keeps. Left out otherwise  |
| `loading`      | boolean | `true` while the current entry opens, and `status` then says what it does once open. Left out otherwise |

The entry has these keys:

| Key          | Type   | Meaning                                                                             |
|--------------|--------|-------------------------------------------------------------------------------------|
| `source`     | string | `local`, `radio`, `podcast`, or the server's kind and number, such as `subsonic:3` |
| `title`      | string | The title                                                                           |
| `artist`     | string | The artist, or empty when unknown                                                   |
| `album`      | string | The album, or empty when unknown                                                    |
| `id`         | number | The entry's ID, as `gofi queue` lists it                                            |
| `durationMs` | number | The length in milliseconds                                                          |
| `year`       | number | The year                                                                            |

With [jq](https://jqlang.org), this prints the current title, or the status when nothing is current, for every state gofi sends:

```bash
gofi status --follow --json |
  jq -r --unbuffered '.entry.title // .status'
```

## Commands That Work While gofi Runs

Commands that change settings, stations, playlists, favorites, the history or the library go through the running gofi, so it takes the change at once. With no gofi running, they change the database themselves:

- [`gofi config`](../../reference/cli-reference/config/) `set`, `reset`, `import`, and also `get`, `list` and `export`
- [`gofi radio add`](../../reference/cli-reference/radio/add/), [`import`](../../reference/cli-reference/radio/import/) and [`remove`](../../reference/cli-reference/radio/remove/)
- [`gofi podcast add`](../../reference/cli-reference/podcast/add/), [`import`](../../reference/cli-reference/podcast/import/), [`refresh`](../../reference/cli-reference/podcast/refresh/) and [`remove`](../../reference/cli-reference/podcast/remove/), for which the running gofi fetches the feeds
- [`gofi playlist create`](../../reference/cli-reference/playlist/create/), [`rename`](../../reference/cli-reference/playlist/rename/), [`delete`](../../reference/cli-reference/playlist/delete/), [`add`](../../reference/cli-reference/playlist/add/), [`remove`](../../reference/cli-reference/playlist/remove/) and [`move`](../../reference/cli-reference/playlist/move/), for which `add` takes the running gofi's queue
- [`gofi favorite add`](../../reference/cli-reference/favorite/add/) and [`remove`](../../reference/cli-reference/favorite/remove/), for which `--current` takes the running gofi's current track
- [`gofi history clear`](../../reference/cli-reference/history/clear/)
- [`gofi source search`](../../reference/cli-reference/source/search/)
- [`gofi local scan`](../../reference/cli-reference/local/scan/), which shows the running gofi's scan progress

These commands only read the database, so they work alongside a running gofi, or without one:

- [`gofi local search`](../../reference/cli-reference/local/search/), [`gofi radio list`](../../reference/cli-reference/radio/list/), [`gofi podcast list`](../../reference/cli-reference/podcast/list/), [`episodes`](../../reference/cli-reference/podcast/episodes/) and [`export`](../../reference/cli-reference/podcast/export/), [`gofi playlist list`](../../reference/cli-reference/playlist/list/) and [`show`](../../reference/cli-reference/playlist/show/), [`gofi favorite list`](../../reference/cli-reference/favorite/list/), [`gofi history`](../../reference/cli-reference/history/), [`gofi source list`](../../reference/cli-reference/source/list/), [`gofi scrobble status`](../../reference/cli-reference/scrobble/status/) and [`gofi auth status`](../../reference/cli-reference/auth/status/)
- [`gofi source test`](../../reference/cli-reference/source/test/), which also reads the source's credentials, asking for the secrets file's passphrase when they live there, and keeps nothing it reads. A SoundCloud source's test renews its sign-in, so it needs gofi closed

After an upgrade, these commands refuse to read the database until gofi upgrades it. Start gofi, or restart it if it still runs, and they read it again.

## Commands That Need gofi Closed

Credentials never cross gofi's socket, so the commands that save or remove them work only while gofi is closed:

| Command                                                                                                                                                                                 | While gofi runs, prints                                                           |
|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------|
| [`gofi source add`](../../reference/cli-reference/source/add/)                                                                                                                                         | `gofi: already running: add sources from its Sources view, or quit it first`      |
| [`gofi source add youtube`](../../reference/cli-reference/source/add/youtube/)                                                                                                                         | `gofi: already running: add YouTube from its Sources view, or quit it first`      |
| [`gofi source edit`](../../reference/cli-reference/source/edit/)                                                                                                                                       | `gofi: already running: edit sources from its Sources view, or quit it first`     |
| [`gofi source remove`](../../reference/cli-reference/source/remove/)                                                                                                                                   | `gofi: already running: remove sources from its Sources view, or quit it first`   |
| [`gofi source test`](../../reference/cli-reference/source/test/) of a SoundCloud source                                                                                                                | `gofi: already running: a SoundCloud test renews its sign-in, so quit gofi first` |
| [`gofi scrobble listenbrainz login`](../../reference/cli-reference/scrobble/listenbrainz/login/), [`lastfm login`](../../reference/cli-reference/scrobble/lastfm/login/), [`logout`](../../reference/cli-reference/scrobble/logout/) | `gofi: scrobble: already running (data directory ...)`                            |
| [`gofi auth init`](../../reference/cli-reference/auth/init/)                                                                                                                                           | `gofi: auth: already running (data directory ...)`                                |

The TUI's [Sources view](../../sources/#the-sources-view) adds, edits, signs in and removes servers while gofi runs.

`gofi version`, `gofi help` and `gofi completion` never touch the database. `gofi doctor` only reads the settings, and while gofi runs it asks gofi for its output device and ffmpeg rather than opening a second device. Nor do [`gofi radio search`](../../reference/cli-reference/radio/search/) and [`gofi radio browse`](../../reference/cli-reference/radio/browse/), which ask [radio-browser.info](../../sources/radio/#finding-stations-on-radio-browserinfo) themselves, so they work whether gofi runs or not. `gofi radio add --from-browser` goes through the running gofi as any `gofi radio add` does.

## The Socket

The socket is `$XDG_RUNTIME_DIR/gofi/<id>.sock`, where the ID comes from the data directory's path, so a gofi with another `--data-dir` has a socket of its own. Only you can use it: it is created with mode 0600, and on Linux and macOS gofi also refuses connections from other users. The protocol is JSON-RPC 2.0 messages, one per line, and its details are internal to gofi, so script against the commands rather than the socket.

A Unix socket's path is limited to about 100 bytes. If `$XDG_RUNTIME_DIR` is long enough to push the socket path past that, gofi on Linux and macOS puts the socket in a private folder of its own instead, `$TMPDIR/gofi-<uid>`, created with mode 0700 and checked to be yours. The TUI and the commands agree on that path, so remote control works the same.
