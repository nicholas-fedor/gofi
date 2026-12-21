---
title: First Run
description: Set up your music and play your first track
weight: 2
---

Start gofi in a terminal of at least 80×24.

```bash
gofi
```

## Welcome Screen

On the first start, set up your music and a theme:

1. **Music folders.** gofi suggests your system's music folder. **+ add folder** adds more.
2. **Servers.** Add a Jellyfin, Navidrome, or Plex server. You can also add a radio station.
3. **Theme.** Use `←` and `→` to preview the themes.

**Start** saves your choices and scans the folders. **Skip** goes straight to the library.

You can change everything later in [Settings](../../usage/settings/) and [Sources](../../usage/sources/).

## Playing a Track

1. Move to an album with the arrow keys.
2. Press `enter` to open it.
3. Press `enter` on a track to play it.

| Key        | Does                                                                  |
|------------|-----------------------------------------------------------------------|
| `space`    | Play or pause                                                         |
| `n`, `p`   | Next or previous track                                                |
| `←`, `→`   | Seek                                                                  |
| `/`        | Search every source                                                   |
| `1` to `7` | Switch views                                                          |
| `esc`      | Go back                                                               |
| `?`        | Show the main keys                                                    |
| `q`        | Quit gofi or close the [background service](../../usage/service/) TUI |

gofi remembers the queue and your position when you quit. Press `space` to continue.

See [Keys](../../usage/keys/) for the rest.
