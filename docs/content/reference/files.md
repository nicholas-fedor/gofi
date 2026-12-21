---
title: Files and Paths
description: Where gofi keeps its database, themes, cover art, log and socket, and how to move the data directory
weight: 1
---

gofi keeps its files in the XDG base directories, each in a `gofi` folder of its own. It has no configuration file: [settings](../../usage/settings/) live in the database.

## Linux

| Directory               | Default                | Holds                                                                                                                                  |
|-------------------------|------------------------|----------------------------------------------------------------------------------------------------------------------------------------|
| `$XDG_DATA_HOME/gofi`   | `~/.local/share/gofi`  | The database `gofi.db` and the files SQLite keeps beside it, the lock `gofi.lock`, database backups, and `secrets.age` if you chose it |
| `$XDG_CONFIG_HOME/gofi` | `~/.config/gofi`       | Imported themes, in `themes/`                                                                                                          |
| `$XDG_CACHE_HOME/gofi`  | `~/.cache/gofi`        | Cover art, in `art/`, and the station IDs of the last radio-browser.info search, in `radio-search.json`                                |
| `$XDG_STATE_HOME/gofi`  | `~/.local/state/gofi`  | The log, `gofi.log`, and the previous one, `gofi.log.1`                                                                                |
| `$XDG_RUNTIME_DIR/gofi` | `/run/user/<uid>/gofi` | The remote control socket                                                                                                              |

gofi ignores an XDG variable set to a relative path, and uses the default instead. The music folder it offers on the first run is your system's music folder, `$XDG_MUSIC_DIR`, which is `~/Music` on most systems.

## macOS and Windows

| System  | Data, config, state and socket       | Cache                       |
|---------|--------------------------------------|-----------------------------|
| macOS   | `~/Library/Application Support/gofi` | `~/Library/Caches/gofi`     |
| Windows | `%LOCALAPPDATA%\gofi`                | `%LOCALAPPDATA%\cache\gofi` |

On these systems the database, the lock, `secrets.age`, `themes/`, the log and the socket share one folder.

## Permissions

gofi creates its directories readable by you only (mode 0700), and its files with mode 0600: the database and its backups, the lock, `secrets.age`, the log, the socket, `radio-search.json`, and exported settings and themes. Directories that already exist keep their permissions. Commands that only read, such as `gofi config list` on a fresh system, create nothing.

## The Database

`gofi.db` is a SQLite database. It holds:

- the library index of your music folders
- the queue and the settings
- your stations, your playlists and your favorites
- the history of what you played, with each item's play count
- the podcasts you follow, with their episodes and how far you played each
- the sources you added: their names, addresses and user names, never their credentials
- the plays waiting for ListenBrainz and Last.fm

When a new gofi needs a newer database layout, it backs the database up first, as `gofi.db.v<old version>-<date and time>.bak` beside it, then upgrades it in place. gofi never deletes these backups, so remove old ones yourself once the new version works. An older gofi refuses a database that a newer one has upgraded, with `database was created by a newer gofi: schema 19, this gofi knows 18` or similar, rather than damage it.

## Logs

The running gofi, the TUI or `gofi serve`, writes its log to `$XDG_STATE_HOME/gofi/gofi.log`, never to the terminal, since that would draw over the screen. Whenever the log grows past 5 MiB, at the start or while gofi runs, gofi moves it to `gofi.log.1`, replacing the one before. Each line is a JSON object with the level, the time and the message.

The log level is `info` by default. Raise it for a session to see more:

```bash
gofi --debug
gofi --log-level debug
GOFI_LOG_LEVEL=debug gofi
```

`--log-level` takes `debug`, `info`, `warn` or `error`. `--debug` is short for `--log-level debug`, and a `--log-level` given alongside it wins. Both win over `GOFI_LOG_LEVEL`. URLs in logged network errors lose their query string, fragment and user info. The log never contains a token.

Some libraries gofi uses print warnings of their own, such as the FLAC decoder's for each frame of a track at 176.4 kHz or 24 kHz. The TUI writes each one to the log once. Commands such as `gofi local scan` drop them, and print them to stderr at the debug level.

## Another Data Directory

`--data-dir`, or the `GOFI_DATA_DIR` variable, points gofi at another data directory, with its own database, lock and secrets file:

```bash
gofi --data-dir ~/gofi-test
GOFI_DATA_DIR=~/gofi-test gofi status
```

The directory is used as it is, without a `gofi` folder added inside it. The flag takes priority over the variable. Each data directory has a remote control socket of its own, so pass the same `--data-dir` to the commands that talk to that gofi. A second gofi with another data directory can run beside it. They share the log, the cover art cache and the imported themes.

## Starting Over

To reset everything, close gofi and remove its directories. On Linux:

```bash
rm -r ~/.local/share/gofi ~/.config/gofi ~/.cache/gofi ~/.local/state/gofi
```

If your credentials are in the keyring, remove the items of the service `gofi` with your keyring's own tool too, such as Seahorse or KWalletManager. To reset only the settings, run `gofi config reset`.
