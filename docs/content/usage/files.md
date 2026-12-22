---
title: Files and Paths
description: Where gofi keeps its database, themes, cache, and log
weight: 35
---

| Files                                       | Linux                 | macOS                                | Windows                     |
|---------------------------------------------|-----------------------|--------------------------------------|-----------------------------|
| Database, encrypted credentials, and backups | `~/.local/share/gofi` | `~/Library/Application Support/gofi` | `%LOCALAPPDATA%\gofi`       |
| Themes in `themes/`                         | `~/.config/gofi`      | `~/Library/Application Support/gofi` | `%LOCALAPPDATA%\gofi`       |
| Log                                         | `~/.local/state/gofi` | `~/Library/Application Support/gofi` | `%LOCALAPPDATA%\gofi`       |
| Cover art cache                             | `~/.cache/gofi`       | `~/Library/Caches/gofi`              | `%LOCALAPPDATA%\cache\gofi` |

On Linux, gofi follows `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, and `XDG_CACHE_HOME`.

## Database

`gofi.db` contains your settings, library index, queue, playlists, favorites, history, stations, and podcasts. It never contains credentials.

Before an upgrade changes the database, gofi saves a copy beside it. The copy is named `gofi.db.v<version>-<date>.bak`. gofi does not delete old copies.

## Log

- `gofi.log` is the current log. Settings › Log shows this session's entries.
- `gofi.log.1` is the previous one. gofi starts a new log at 5 MiB.

Start gofi with `--debug` to log more detail.

## Another Data Directory

`--data-dir` runs gofi with a separate database.

```bash
gofi --data-dir ~/gofi-test
gofi --data-dir ~/gofi-test status
```

- You can set `GOFI_DATA_DIR` instead.
- Only one gofi can run per data directory.
- Every data directory shares the same log, cache, and themes.

## Starting Over

To reset only the settings, run `gofi config reset`.

To remove everything, close gofi and delete the directories in the table at the top. This does it on Linux.

```bash
rm -r ~/.local/share/gofi ~/.config/gofi ~/.cache/gofi ~/.local/state/gofi
```

Then delete the items of the service `gofi` in your keyring.
