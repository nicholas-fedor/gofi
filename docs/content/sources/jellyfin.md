---
title: Jellyfin
description: Add a Jellyfin server with Quick Connect or a password, and keep only its access token
weight: 3
---

gofi signs in to [Jellyfin](https://jellyfin.org) with Quick Connect, so it never sees your password, or with a password, which it trades for an access token at once. Either way it keeps only the token.

## Adding the server

### Quick Connect

Quick Connect must be turned on in the server. From the shell, with gofi closed:

```bash
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
```

gofi prints a code, shown here as `<code>`, and waits:

```text
Enter this code in Jellyfin's Quick Connect to let gofi sign in:

  <code>

Waiting for approval...
```

Enter the code in Jellyfin's Quick Connect, signed in as the user gofi should play as. gofi waits up to 5 minutes, then prints `Added den`, with `jellyfin` and the server's version in brackets. When the time runs out, it prints `the sign-in was not approved in time, run the command again`.

In the TUI, choose **Jellyfin** in the [add source menu](/sources/#adding-sources), which `n` in the Sources view and **+ Add source** open, or **+ Jellyfin** on the first run's Welcome screen. Either opens **Add Jellyfin**. Enter the **Server URL** and press `enter`: the dialog shows the **Quick Connect code** and **Waiting for approval in Jellyfin** until you approve it. If the server has Quick Connect off, the dialog says `Quick Connect is off on this server`.

### Password

```bash
gofi source add jellyfin den https://jellyfin.example.com --user you
```

gofi asks for the password on the terminal, without echoing it. In the TUI's dialog, **Use password** switches to the **Username** and **Password** fields, and **Quick Connect** switches back.

## What gofi stores

The access token, in the [secrets store](/security/). The database keeps the server's address, your user name and the device ID gofi signed in as. Each sign-in uses a new device ID, and removing the server from gofi does not sign that device out of Jellyfin.

The token goes in a request header, so use an `https://` address for a server you reach over a network you do not trust. gofi warns about a plain `http://` address outside your private network, as it does [for Subsonic](/sources/subsonic/#what-gofi-stores).

## Browsing and playing

- **Albums** come in pages, with every sort order: Recently added, Name, Artist, Year, Most played and Random.
- **Artists** list the album artists, and **Tracks** every track.
- **Songs** in FLAC, MP3, WAV and Ogg Vorbis stream as they are. The server transcodes other formats to MP3 at 320 kbps. [Seeking](/playback/seeking/#server-songs) uses byte ranges, or the server's transcoding from the seek position.
- **Covers** come from the server.
- **ReplayGain** comes from the server's normalization gain for the track and the album.
- **Plays** are reported to the server, which marks them played. See [Scrobbling](/scrobbling/#your-music-servers).

## Signing in again

When the token stops working, the card reads `▲ sign in`. Press `enter` on it in the Sources view to sign in again with Quick Connect, or switch to the password. With gofi closed, `gofi source edit NAME --quick-connect` or `--password` does the same, and keeps the device gofi already has on the server. See [Signing in again](/sources/#signing-in-again).
