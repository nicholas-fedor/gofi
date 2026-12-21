---
title: Plex
description: Link a Plex Media Server through plex.tv, and how gofi chooses a secure address
weight: 4
---

gofi links to [Plex](https://www.plex.tv) through plex.tv: you approve gofi in your Plex account, so gofi never sees your password.

## Linking

From the shell, with gofi closed:

```bash
gofi source add plex den
```

gofi prints a link to app.plex.tv and waits. Open it, sign in to Plex if asked, and approve gofi. gofi waits until plex.tv lets the link expire, or up to 5 minutes when plex.tv gives no expiry, then adds your server and prints `Added den`, with the server's name and the address gofi chose. When the time runs out, it prints `the sign-in was not approved in time, run the command again`.

If your account has several servers, give the name of the one to add:

```bash
gofi source add plex den --server "Living Room"
```

Without `--server`, gofi lists the servers' names so you can pick one. The name matches whatever its case.

In the TUI, choose **Plex** in the [add source menu](../#adding-sources), which `n` in the Sources view and **+ Add source** open, or **+ Plex** on the first run's Welcome screen. Either opens **Link Plex**. It shows a short code with **Open plex.tv/link and enter:** and counts down, as in **Waiting for approval · expires in 3:58**. Open [plex.tv/link](https://plex.tv/link) on any device, enter the code, and gofi adds the server. **Copy link** copies the address and **Copy code** copies the code, where your terminal allows it. When the account has several servers, the dialog asks you to **Choose a server**. When the code expires, the dialog says `The code expired`. Close it and start again.

## Choosing an Address

plex.tv lists every address of your server: on your network, from outside it, and through Plex's relay. gofi tries them all at once, checks that each one that answers is your server, and keeps the best:

1. `https` on your network.
2. `https` from outside it.
3. `https` through the relay.
4. Plain `http`, only to a private, loopback, link-local or Tailscale (100.64.0.0/10) IP address, and only when the server does not require secure connections.

gofi never sends your Plex token over plain `http` to a public address or to a host name. When no address qualifies, the add fails with `no address of the Plex server answered`, and says when it skipped plain `http` addresses for that reason. gofi chooses the address when you add or link the server, and keeps it.

## What gofi Stores

Your plex.tv account token and the server's access token, in the [secrets store](../../reference/security/). The database keeps the address gofi chose and the IDs plex.tv gave gofi. Removing the server from gofi does not remove gofi from your Plex account's authorized devices.

## Browsing and Playing

- **Albums** come in pages, in the orders Recently added, Name, Artist, Year, Most played and Random. Once gofi has copied the server's lists, they also come by Genre, Tracks and Length.
- **Genre…** and **Decade…** in the sort menu of the Albums view list the genres and decades of the albums of every music library, and then that genre's or decade's albums in the order chosen. See [Browsing by genre or decade](../../usage/tui/library/#browsing-by-genre-or-decade).
- **Artists** and **Tracks** list the server's music libraries. Artists come by name or recently added, and by album count once gofi has copied the server's lists. Tracks come in every sort order: Artist, Title, Album, Recently added and Length.
- **Songs** stream as the original file, without transcoding. [Seeking](../../usage/playback/seeking/#server-songs) uses byte ranges, so it works for WAV, MP3, MP2 and FLAC with a seek table. WebM and fragmented MP4 files seek to the nearest point their index names. Other formats cannot seek.
- **Covers** come from the server.
- **ReplayGain** comes from the server's loudness analysis of the track and the album.
- **Plays** are reported to the server's timeline and scrobbled. See [Scrobbling](../../usage/scrobbling/#your-music-servers).
- **Lyrics** come from the lyrics Plex keeps for a track, such as an `.lrc` or `.txt` file beside it. See [Lyrics](../../usage/tui/now-playing/#lyrics).

## Linking Again

When plex.tv signs gofi out, the card reads `▲ not linked` and a **Plex not linked** toast appears. Press `enter` on the card in the Sources view to link again, or **Link again** in its [Edit dialog](#editing-the-server). See [Signing in again](../#signing-in-again).

## Editing the Server

`e` or **Edit** on the server's card in the Sources view opens **Edit** and the server's name, such as **Edit Plex**. It has the **Name** field, then **Link again** at the left, and **Cancel** and **Save**. **Save** renames the server, as [Editing sources](../#editing-sources) explains. **Link again** closes the Edit dialog and opens **Link Plex**, which signs in to the server again, so a name you typed and did not save is dropped.
