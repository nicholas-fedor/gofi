---
title: Playlists and Favorites
description: Playlists, favorites, and playback history
weight: 24
---

gofi's playlists can mix tracks and podcast episodes from every source. They cannot contain radio stations.

## Adding Tracks

Press `P` on a track or album. Pick a playlist or create a new one.

The menu also lists a server's own playlists when the track comes from that server.

## Editing Playlists

Press `4` for gofi's playlists. `ctrl+s` switches to those of a server, YouTube, or SoundCloud.

| Key      | In the list         | Inside a playlist    |
|----------|---------------------|----------------------|
| `enter`  | Open the playlist   | Play from this track |
| `n`      | Create a playlist   |                      |
| `e`      | Rename it           | Rename it            |
| `x`      | Delete the playlist | Remove the track     |
| `X`      |                     | Delete the playlist  |
| `J`, `K` |                     | Move the track       |

The same keys edit a server's playlists. [Server Comparison](../sources/#server-comparison) lists which ones you can edit. YouTube and SoundCloud playlists are read-only.

### From the Shell

```bash
gofi playlist create Road Trip
gofi playlist add Road Trip --current
gofi playlist add Road Trip --queue
gofi playlist show Road Trip
gofi playlist remove Road Trip 3
gofi playlist play Road Trip --shuffle
```

See [`gofi playlist`](../cli-reference/playlist/) for the other commands.

### Unavailable Tracks

Playback skips tracks that can no longer play. The playlist marks them:

- `source removed` means you removed its source from gofi.
- `missing` means the source no longer has the track.

## Favorites

- `*` marks a track, album, artist, or radio station.
- **Favorites** in the Playlists view lists them all.
- `F` in the Albums and Tracks views shows only favorites.

Navidrome, other Subsonic servers, and Jellyfin share their favorites with gofi. Changes go both ways. Favorites from other sources stay in gofi.

```bash
gofi favorite add --current
gofi favorite add --current --album
gofi favorite list
```

## History

**Recently played** in the Playlists view lists what you played. A play counts after 30 seconds. A shorter track counts at its end.

```bash
gofi history --limit 10
gofi history clear
```
