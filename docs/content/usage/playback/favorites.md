---
title: Favorites
description: Mark tracks, albums, artists and radio stations as favorites, from any source, and what happens when a source goes
weight: 7
---

gofi keeps your favorites in its database: tracks and podcast episodes, albums and artists from your music folders, your servers and YouTube, and your radio stations. Each favorite keeps the title, artist, album and length it had when you marked it. The favorites then list without asking their sources first.

## In the TUI

`*` marks the row under the cursor as a favorite, or unmarks it when it is one: a track, an album or an artist in the [library views](../../tui/library/) and in [Search](../../tui/search/), an entry of the [Queue view](../../tui/queue/), a station in the [Radio view](../../tui/radio/) or in [Browse](../../tui/radio/#browse), which adds it to your stations first, or what plays in the [Now playing view](../../tui/now-playing/) and the [mini player](../../tui/#mini). The player's [favorite star](../../tui/#shuffle-repeat-and-favorite), after repeat, marks or unmarks what plays with a click. A toast says what changed, such as `Added to favorites` over `Reckoner · Radiohead`. Every list marks its favorites with a `*` where the `▶` of what plays shows, Search marks its favorite albums and tracks before their titles, the player follows a favorite's title with a `*`, the Radio view lists the favorite stations first, and the Albums and Tracks views' top borders offer a `☆ favorites` toggle, which `F` turns on and off.

[Favorites](../../tui/library/#favorites), the first of gofi's own lists in the Playlists view, lists every favorite, newest first, with its kind's icon and its source. `enter` plays a track or a station, or opens an album or an artist on its source, and `x` removes the favorite under the cursor. A change `gofi favorite` makes while gofi runs shows at once.

## Marking Favorites

[`gofi favorite`](../../../reference/cli-reference/favorite/) marks and lists them from the shell:

| Command                                                                         | Does                                                               |
|---------------------------------------------------------------------------------|--------------------------------------------------------------------|
| [`gofi favorite add --current`](../../../reference/cli-reference/favorite/add/)                   | Marks the track playing                                            |
| [`gofi favorite add --current --album`](../../../reference/cli-reference/favorite/add/)           | Marks the album of the track playing                               |
| [`gofi favorite add --current --artist`](../../../reference/cli-reference/favorite/add/)          | Marks the artist of the track playing                              |
| [`gofi favorite add --station NAME`](../../../reference/cli-reference/favorite/add/)              | Marks one of your [radio stations](../../../sources/radio/) by its name    |
| [`gofi favorite remove ...`](../../../reference/cli-reference/favorite/remove/)                   | Unmarks what the same flags name                                   |
| [`gofi favorite list`](../../../reference/cli-reference/favorite/list/)                           | Lists the favorites, newest first, with their kind                 |
| [`gofi favorite list --kind KIND`](../../../reference/cli-reference/favorite/list/)               | Lists only the tracks, albums, artists or stations                 |

```bash
gofi favorite add --current
gofi favorite add --current --album
gofi favorite add --station "Groove Salad"
gofi favorite list --kind album
```

`--current` takes the track playing, or the one a stopped queue is on. While gofi is closed, it is the one in the queue gofi resumes on its next start. While a radio station plays, `--current` marks the station, as long as it is one of your stations. A station you played from Browse without adding it cannot be a favorite until you add it, with `*` in Browse or with [`gofi radio add`](../../../reference/cli-reference/radio/add/).

Marking a favorite twice keeps the first, and says so: `The track Angel by Massive Attack is already a favorite.` Unmarking one that is not a favorite says that too. Neither is an error.

```text
station  Groove Salad                               -
artist   Massive Attack                             -
album    Mezzanine       Massive Attack             -
track    Angel           Massive Attack  Mezzanine  6:19
```

### Artists

A playing track does not tell gofi its artist's reference on the server, so `--current --artist` keeps the artist by the name the track gives. For your music folders, that name is the artist's reference. A podcast episode is a favorite as a track only, and a station as a station.

## Favorites a Server Keeps

Navidrome, other Subsonic servers and Jellyfin keep favorites of their own, which Subsonic calls stars. gofi follows them, so a favorite of a track, an album or an artist on such a server is the server's:

- Marking or unmarking one in gofi marks or unmarks it on the server first. When the server does not answer, gofi shows `Could not change favorites` and its favorites stay as they were.
- A favorite you mark in another app shows in gofi at its next check of the server: as gofi starts, every 15 minutes, and after a refresh.
- The first time gofi checks a server, it marks there every favorite gofi kept of the server's items. A favorite the server cannot mark, such as an artist gofi kept by its name, goes.
- `gofi favorite` changes a favorite a server keeps only while gofi runs.

Plex keeps no favorites of its own, so gofi keeps those of a Plex server's items itself, as it does for your music folders, YouTube and your radio stations.

## Favorites Whose Source Is Gone

A favorite stays when its source goes, and `list` marks why it cannot play, as it does for [playlists](../playlists/#entries-whose-source-is-gone):

| Mark             | Means                                                                                          |
|------------------|------------------------------------------------------------------------------------------------|
| `source removed` | gofi no longer has the favorite's source, such as a server or YouTube account you removed      |
| `missing`        | The source is there but no longer holds it, such as a file that moved or a station you removed |

gofi tells from its own database and your files, without asking any server, so a server that is down for a moment still counts as there.

## What a Favorite Keeps

Each favorite keeps its kind, the source it plays from, the reference that source knows it by, and the details gofi shows. The reference is not an address and contains no credential: a file is its path, a server song its ID on the server, a podcast episode its number in gofi's database, and a station its number among your stations, never its stream's address. Renaming a station keeps it a favorite. Removing it and adding another that happens to get its number does not make the new one a favorite.

## While gofi Runs

While gofi runs, `add` and `remove` go through it, so it makes the change as the one writer of its database, and `--current` takes the track it is playing. `list` reads the database alongside it. With gofi closed, `add` and `remove` write the database themselves. See [Remote control](../../remote-control/#commands-that-work-while-gofi-runs).
