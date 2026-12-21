---
title: Jellyfin
description: Add a Jellyfin server with Quick Connect or a password, and keep only its access token
weight: 3
---

gofi signs in to [Jellyfin](https://jellyfin.org) with Quick Connect, so it never sees your password, or with a password, which it trades for an access token at once. Either way it keeps only the token.

## Adding the Server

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

Enter the code in Jellyfin's Quick Connect, signed in as the user gofi should play as. gofi waits up to 5 minutes, then prints `Added den`, with `Jellyfin` and the server's version in brackets. When the time runs out, it prints `the sign-in was not approved in time, run the command again`.

In the TUI, choose **Jellyfin** in the [add source menu](../#adding-sources), which `n` in the Sources view and **+ Add source** open, or **+ Jellyfin** on the first run's Welcome screen. Either opens **Add Jellyfin**. Enter the **Server URL** and press `enter`: the dialog shows the **Quick Connect code** and **Waiting for approval in Jellyfin** until you approve it, for up to 5 minutes. **Copy code** copies the code, where your terminal allows it. When the time runs out, it says `The code expired`. If the server has Quick Connect off, the dialog says `Quick Connect is off on this server`.

### Password

```bash
gofi source add jellyfin den https://jellyfin.example.com --user you
```

gofi asks for the password on the terminal, without echoing it. In the TUI's dialog, **Use password** switches to the **Username** and **Password** fields, and **Quick Connect** switches back.

## What gofi Stores

The access token, in the [secrets store](../../reference/security/). The database keeps the server's address, your user name and the device ID gofi signed in as. Adding a server uses a new device ID, and signing in to it again keeps that one. Removing the server from gofi does not sign that device out of Jellyfin.

The token goes in a request header, so use an `https://` address for a server you reach over a network you do not trust. gofi warns about a plain `http://` address outside your private network, as it does [for Subsonic](../subsonic/#what-gofi-stores).

## Browsing and Playing

- **Albums** come in pages, in the orders Recently added, Name, Artist, Year, Most played and Random. Once gofi has copied the server's lists, they also come by Genre, Tracks and Length.
- **Artists** list the album artists, by name or recently added, and by album count once gofi has copied the server's lists. **Tracks** list every track, in every sort order: Artist, Title, Album, Recently added and Length.
- **Songs** in FLAC, MP3, WAV and Ogg Vorbis stream as they are. While ffmpeg is installed, so do Ogg of any codec, ALAC, AAC, AIFF, Monkey's Audio and WavPack. The server transcodes other formats to MP3 at 320 kbps. [Seeking](../../usage/playback/seeking/#server-songs) uses byte ranges, or the server's transcoding from the seek position.
- **Covers** come from the server.
- **ReplayGain** comes from the server's normalization gain for the track and the album.
- **Plays** are reported to the server, which marks them played. See [Scrobbling](../../usage/scrobbling/#your-music-servers).
- **Lyrics** come from the server, synced where Jellyfin has them. See [Lyrics](../../usage/tui/now-playing/#lyrics).

## Signing In Again

When the token stops working, the card reads `▲ sign in`. Press `enter` on it in the Sources view to sign in again with Quick Connect, or switch to the password. Its [Edit dialog](#editing-the-server) signs in again the same ways. With gofi closed, `gofi source edit NAME --quick-connect` or `--password` does the same, and keeps the device gofi already has on the server. See [Signing in again](../#signing-in-again).

## Editing the Server

`e` or **Edit** on the server's card in the Sources view opens **Edit** and the server's name, such as **Edit Jellyfin**. It shows the **Name** and **Server URL** fields in the Quick Connect layout, with the server's details filled in, then **Cancel** and **Save**.

- **Quick Connect.** `enter` in the **Server URL** starts Quick Connect, and once you approve the code in Jellyfin, the edit is saved with the new token. gofi signs in as the same device it already has on the server.
- **Password.** **Use password** switches to **Name**, **Server URL**, **Username** and **Password**, and **Quick Connect** switches back. **Save** with no password keeps the stored token and checks it at the new address. A changed **Username** needs a password or Quick Connect, since the token belongs to the old user, and **Save** without one reads `Sign in again to change the user`.

[Editing sources](../#editing-sources) covers what saving keeps and what the status line says. With gofi closed, `gofi source edit` does the same from the shell, as [Editing a source](../#editing-a-source) explains.
