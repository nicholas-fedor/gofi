---
title: Navidrome and Subsonic
description: Add a Navidrome or other Subsonic-compatible server, with a salted token or an API key
weight: 2
---

gofi works with [Navidrome](https://www.navidrome.org) and any other server that speaks the Subsonic API. It never stores your password: it turns it into a salted token at once.

## Adding the Server

In the TUI, choose **Navidrome / Subsonic** in the [add source menu](../#adding-sources), which `n` in the [Sources view](../#the-sources-view) and **+ Add source** open, or **+ Navidrome** on the first run's Welcome screen. Either opens **Add Navidrome / Subsonic**. Fill in the **Server URL**, **Username** and **Password**. **Test** checks them without saving anything, and shows the server and its albums, such as `Connected · Navidrome 0.58 · 2,104 albums`. **Add source** adds the server, and the Sources view tests it at once.

From the shell, with gofi closed:

```bash
gofi source add subsonic home https://music.example.com --user you
```

gofi asks for the password on the terminal, without echoing it, signs in, and prints `Added home`, with the server's software and version in brackets. To sign in with an API key instead, where the server offers one:

```bash
gofi source add subsonic home https://music.example.com --api-key
```

gofi then asks for the key. In the TUI, **Use API key** beside **Test** switches the dialog to the key, and **Use password** switches it back. Editing a source opens on the way it signs in, and after a switch to the other way the dialog needs that way's password or key.

## What gofi Stores

| Sign-in  | Stored in the secrets store              |
|----------|------------------------------------------|
| Password | A random salt and the token made from it |
| API key  | The key                                  |

The salt and token let anyone who holds them sign in to that server as you, so gofi keeps them in the [secrets store](../../reference/security/) like a password. The token goes with every request, so use an `https://` address for a server you reach over a network you do not trust. gofi warns when you add a plain `http://` address outside your private network:

```text
Warning: the address is plain http outside a private network, so credentials travel unencrypted. Use https if the server offers it.
```

The TUI's dialog shows `× Not encrypted · use https` under the address instead. Neither stops you.

## Browsing and Playing

- **Albums** come in pages, in the orders Recently added, Name, Artist, Year, Most played and Random. Once gofi has copied the server's lists, they also come by Genre, Tracks and Length.
- **Artists** list the server's artists, by name or by album count, and by recently added once gofi has copied the server's lists.
- **Tracks** need a server with OpenSubsonic support. They come by artist until gofi has copied them, and in every sort order after that: Artist, Title, Album, Recently added and Length. Other Subsonic servers show `no track listing on` and the server's name.
- **Songs** stream as the original file, without transcoding. [Seeking](../../usage/playback/seeking/#server-songs) uses byte ranges, or the server's transcoding from a time offset for formats it cannot open partway through.
- **Covers** come from the server.
- **ReplayGain** comes from the OpenSubsonic `replayGain` fields, when the server sends them.
- **Plays** go to the server as now playing and as scrobbles, so its play counts are up to date. See [Scrobbling](../../usage/scrobbling/#your-music-servers).
- **Lyrics** come through OpenSubsonic `songLyrics`, synced where the server has them, or else by artist and title. See [Lyrics](../../usage/tui/now-playing/#lyrics).

## When the Password Changes

When the server refuses the stored token, the card reads `▲ sign in`. gofi reads an HTTP 401, or the Subsonic errors 40 (wrong user name or password), 41 (token sign-in not supported) and 44 (invalid API key), as a refusal rather than the server being offline. Error 50 (not authorized for the operation) is different. The user lacks a permission, such as the one to stream, and a new sign-in does not change that. The card stays connected, and the call that failed shows the server's message. Press `enter` on it in the Sources view to sign in again, with the address and user name filled in, or type the new password in its [Edit dialog](#editing-the-server), or run `gofi source edit NAME --password` with gofi closed. See [Signing in again](../#signing-in-again).

## Editing the Server

`e` or **Edit** on the server's card in the Sources view opens **Edit** and the server's name, such as **Edit Navidrome**, with the server's details filled in:

```text
╭─ Edit Navidrome ─────────────────────────────────────────────╮
│                                                              │
│  Name                                                        │
│   Navidrome▏                                                 │
│  ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔  │
│  Server URL                                                  │
│   https://music.home.lan                                     │
│                                                              │
│  Username                                                    │
│   nick                                                       │
│                                                              │
│  Password                                                    │
│   unchanged                                                  │
│                                                              │
│                                                              │
│                                                              │
│                                                              │
│   Test                                      Cancel    Save   │
│                                                              │
╰──────────────────────────────────────────────────────────────╯
```

The **Password** field reads `unchanged` while it is empty, and an empty password keeps the stored credentials. **Test** checks the sign-in the edit would save, with the stored credentials when the password is empty, and saves nothing. **Save** checks the sign-in at the new address before it stores anything. [Editing sources](../#editing-sources) covers what saving keeps and what the status line says. With gofi closed, `gofi source edit` does the same from the shell, as [Editing a source](../#editing-a-source) explains.
