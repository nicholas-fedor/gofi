---
title: Sources
description: Add and manage your music folders, servers, and streaming services
weight: 21
---

| Source                                | What you need                                  |
|---------------------------------------|------------------------------------------------|
| [Local folders](local/)               | A folder of audio files                        |
| [Navidrome and Subsonic](subsonic/)   | A server account                               |
| [Jellyfin](jellyfin/)                 | A server account                               |
| [Plex](plex/)                         | A Plex account                                 |
| [YouTube and YouTube Music](youtube/) | ffmpeg. An account and yt-dlp are optional     |
| [SoundCloud](soundcloud/)             | ffmpeg and an app you register with SoundCloud |
| [Internet radio](radio/)              | Nothing                                        |
| [Podcasts](podcasts/)                 | The podcast's feed address                     |

## Adding a Source

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose a server, YouTube, or SoundCloud.

Add these elsewhere:

- **Music folders** in Settings › Library.
- **Radio stations** in the Radio view (`6`).
- **Podcasts** from the shell.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. These commands handle credentials and do not work while gofi runs.

```bash
gofi source add subsonic home https://music.example.com --user you
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
gofi source add plex living-room
gofi source add youtube
gofi source add soundcloud
```

{{< /tab >}}
{{< /tabs >}}

A source's name can contain letters, digits, dots, dashes, and `_`. See [Credentials](../credentials/) for where gofi stores your sign-ins.

## Managing Sources

The Sources view shows a card for each source.

| Key     | Does                                                           |
|---------|----------------------------------------------------------------|
| `n`     | Add a source                                                   |
| `e`     | Edit the source                                                |
| `t`     | Test the connection                                            |
| `enter` | Sign in again or test the connection                           |
| `i`     | Include or exclude the source from search                      |
| `x`     | Remove the source, its credentials, and its tracks in the queue |

Each card shows a status:

| Status        | Means                                                         |
|---------------|---------------------------------------------------------------|
| `connected`   | The server answered                                           |
| `not checked` | The server has not answered since gofi started                |
| `sign in`     | The server refused your credentials. Press `enter` to sign in |
| `not linked`  | Plex signed gofi out. Press `enter` to link the server        |
| `offline`     | The server did not answer                                     |

### From the Shell

Quit gofi before you run `edit` or `remove`.

```bash
gofi source list
gofi source test home
gofi source edit home --name den
gofi source edit den --url https://music.example.com
gofi source edit den --password
gofi source search den off
gofi source remove den
```

Editing a source or signing in again keeps its tracks in the queue and in your playlists. [`gofi source edit`](../cli-reference/source/edit/) lists every flag.

## Server Comparison

gofi keeps a copy of each server's album and track lists. The music itself streams from the server.

The copy updates at startup and every 15 minutes. Press `ctrl+r` to update it now.

|                       | Navidrome, Subsonic                        | Jellyfin                                            | Plex                              |
|-----------------------|--------------------------------------------|-----------------------------------------------------|-----------------------------------|
| Sign-in               | Password or API key                        | Quick Connect or password                           | Approval on plex.tv               |
| Audio                 | Original file                              | Original file. MP3 when gofi cannot play the format | Original file                     |
| Track list            | With OpenSubsonic support                  | Yes                                                 | Yes                               |
| ReplayGain            | With OpenSubsonic support                  | Yes                                                 | Yes                               |
| Lyrics                | Yes                                        | Yes                                                 | Yes                               |
| Seeking in any format | When the server supports `transcodeOffset` | Yes                                                 | No                                |
| Favorites             | Shared with the server                     | Shared with the server                              | Kept in gofi alone                |
| Playlists             | Editable when you own them                 | Editable when you own them or may edit them         | Editable. Smart playlists are not |

gofi also reports your plays to the server they come from. [Scrobbling](../scrobbling/#music-servers) shows how to turn that off.
