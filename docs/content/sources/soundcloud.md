---
title: SoundCloud
description: Play your SoundCloud likes, reposts and playlists, and search SoundCloud, through SoundCloud's API with your own app
weight: 7
---

gofi plays [SoundCloud](https://soundcloud.com) through SoundCloud's official API, with an app you register yourself. It is off until you add it, and it needs no other program: gofi plays SoundCloud's MP3 streams itself, and ffmpeg decodes its AAC streams.

## Registering an app

SoundCloud lets each person register one app, and reviews it before it works:

1. Sign in to SoundCloud and open [soundcloud.com/you/apps](https://soundcloud.com/you/apps).
2. Register a new app. Give it a name and a short description of what you use it for, such as playing your own likes in a terminal player.
3. Set its redirect URI to exactly `http://127.0.0.1:8765/callback`.
4. Wait for SoundCloud to approve it, then copy its **Client ID** and **Client Secret**.

SoundCloud matches the redirect URI a sign-in sends against the one registered with the app exactly, port included, so gofi always signs in through `http://127.0.0.1:8765/callback`. SoundCloud's own sign-in tooling does the same with its fixed callback.

## Adding your account

### In the TUI

`n` in the [Sources view](/sources/#the-sources-view), or a click on **+ Add source**, opens the add source menu, and its **SoundCloud** opens the Add SoundCloud dialog once gofi has somewhere to keep the credentials, as [Without a keyring](/security/#without-a-keyring) explains:

```text
╭─ Add SoundCloud ─────────────────────────────────────────────╮
│                                                              │
│  Your own app from soundcloud.com/you/apps.                  │
│  Redirect URI http://127.0.0.1:8765/callback                 │
│                                                              │
│  Client ID                                                   │
│   a3Fq9ZkR2mXw7LpT0vBn4CyH6sJd8EuQ                           │
│                                                              │
│  Client secret                                               │
│   ••••••••••••••••••••••••••••••••▏                          │
│  ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔  │
│                                                              │
│                                       Cancel    Add source   │
│                                                              │
╰──────────────────────────────────────────────────────────────╯
```

Register the redirect URI it shows with your app, then type or paste the app's client ID and client secret. `tab` and `↓` move to the next field and the buttons, `enter` in the Client ID moves on, and `enter` in the Client secret, or **Add source**, starts the sign-in:

```text
╭─ Add SoundCloud ─────────────────────────────────────────────╮
│                                                              │
│  Open secure.soundcloud.com/authorize and allow gofi.        │
│                                                              │
│  ◐ Waiting for approval                                      │
│                                                              │
│  Or paste the address your browser opened                    │
│   ▏                                                          │
│  ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔  │
│                                                              │
│   Copy link                                          Cancel  │
│                                                              │
╰──────────────────────────────────────────────────────────────╯
```

**Copy link** copies the sign-in link to your clipboard, through your terminal. Open it and let the app in. When the browser runs on the same machine, it lands on gofi's redirect URI and the source is added. When it runs on another machine, such as over SSH, paste the address the browser ended on into the field and press `enter`. The field does not show what you paste, since the address holds the sign-in's one-time code. gofi waits for the browser and the paste at once, and the first to approve the sign-in wins. When another program holds port 8765, the dialog reads `▲ Cannot listen on 127.0.0.1:8765 · paste the address`, and the paste alone signs in.

The source is called SoundCloud, or `SoundCloud-2` and so on when a source has that name, joins the Sources view and is tested at once. `esc` or **Cancel** closes the dialog and stops listening for the browser. The dialog says what went wrong in its own words:

| Status line                                              | Means                                                                          |
|----------------------------------------------------------|--------------------------------------------------------------------------------|
| `× Enter the client ID`, `× Enter the client secret`     | A field is empty                                                               |
| `× Paste the address your browser opened`                | The address field is empty                                                     |
| `× That is not the redirect address`                     | The pasted address is not `http://127.0.0.1:8765/callback`                     |
| `× That address is not from this sign-in`                | The pasted address carries another sign-in's state, or no code                 |
| `× The SoundCloud account denied access`                 | You refused the app on SoundCloud                                              |
| `× Wrong client ID or client secret`                     | SoundCloud does not know the app, or has not approved it                       |
| `× SoundCloud refused the code · check the redirect URI` | The code expired, or the app's redirect URI is not exactly gofi's              |
| `× SoundCloud is limiting this app for now`              | The app has made too many requests or played its streams for the day           |

An address that is not this sign-in's keeps the dialog waiting, so you can paste again. Any other failure goes back to the form with what you typed, to try again.

### From the shell

With gofi closed:

```bash
gofi source add soundcloud
```

gofi asks for the app's client ID and client secret on the terminal, never as flags or environment variables, then prints the redirect URI and the sign-in link:

```text
Client ID:
Client secret:
Register this redirect URI in your SoundCloud app:

  http://127.0.0.1:8765/callback

Open this link to sign in:

  https://secure.soundcloud.com/authorize?client_id=…&redirect_uri=…&response_type=code&code_challenge=…&code_challenge_method=S256&state=…

Press enter once the browser says gofi has the sign-in. If the browser runs on another machine, paste the address it ended on, then press enter.
Address (not shown):
```

Open the link and let the app in. When the browser runs on the same machine, it lands on `http://127.0.0.1:8765/callback`, where gofi listens, and shows **gofi has the sign-in. You can close this tab.** Press enter, and gofi prints `Added SoundCloud (SoundCloud · nick). It shows in gofi from its next start.`

The source is called SoundCloud unless you name it, such as `gofi source add soundcloud work`. It shows in the sidebar, the Playlists view and search from gofi's next start.

#### Signing in over SSH

When gofi runs on another machine than your browser, such as over SSH, the browser cannot reach gofi's listener, and its page fails to load after you let the app in. That is expected: copy the address from the browser's address bar, which starts with `http://127.0.0.1:8765/callback?code=`, paste it at gofi's `Address` prompt, and press enter. The terminal does not show what you paste. gofi checks that the address is its redirect URI and carries the sign-in's state, so an address from another sign-in is refused with a reason, and you can paste again.

If another program holds port 8765, gofi says so and takes the pasted address alone. A code another program catches is useless to it, since only gofi holds the PKCE verifier that trades it.

### What gofi keeps

The client ID, the client secret and the account's refresh token go to the [secrets store](/security/), one item each. The access token lives in memory alone. SoundCloud's refresh tokens work once: every renewal spends the one gofi holds and gives a new one, which gofi stores at once, before it uses the new access token. If the store cannot take it, such as a locked keyring, gofi keeps it in memory and plays on, writes it again on every later call, and `gofi source test` reports the failure until the store takes it.

A crash in the moment between SoundCloud's answer and the write leaves the store with a spent token. SoundCloud then refuses the sign-in, and [signing in again](#signing-in-again) keeps the source, its name and its songs in the queue, with the app gofi still holds.

## What plays

The [Playlists view](/tui/library/#playlists) lists **Likes**, **Reposts**, then your playlists, each read live in pages. Search finds tracks and playlists, and a search narrowed to tracks or playlists asks SoundCloud for that kind alone. Each track's artist is its uploader, and its cover is its artwork, or its uploader's picture when it has none.

| Track | Plays |
|-------|-------|
| One your account may play in full | Yes, from its stream |
| One SoundCloud serves you as a 30-second preview, such as a Go+ track | No: `preview only` |
| One SoundCloud blocks where you are | No: `unavailable` |
| One whose stream is protected by DRM | No |

gofi lists previews and blocked tracks with their availability, and refuses to play them. It never plays the 30-second preview in place of the track. In a search and in a playlist's detail, such a track is dimmed whole, and reads `preview only` or `unavailable`: in a search left of its length, where the cursor never starts, and in a playlist's detail in place of its artist, where playing the playlist leaves it out. `enter` and `a` on it do nothing in either.

A track plays from the best stream SoundCloud gives it: AAC at 160 kbit/s or 96 kbit/s, or MP3 at 128 kbit/s, over HLS. gofi prefers MP3, which it decodes itself, then AAC, which needs ffmpeg. The stream's address comes from SoundCloud with your access token and leads to SoundCloud's CDN, which gofi asks without it, and the address is never stored, logged or shown. A seek opens the stream again at the segment that holds the new position.

## The play limit

SoundCloud lets an app play 15,000 streams a day, across everyone who uses it, and limits how fast it may ask. gofi counts nothing. When SoundCloud refuses with its limit, gofi says `SoundCloud is limiting this app's requests or plays for now: try again later`, and the source works again once SoundCloud lets it.

## In the Sources view

A SoundCloud source's card shows its host, the account's username, its playlists, Likes and Reposts among them, and whether it is in search, with the account and the count its last test read:

```text
╭─ SoundCloud ─ SoundCloud ─────────────────────────────────────────────────── ● connected ─╮
│ soundcloud.com · nick · 6 playlists · in search                                           │
│ Credentials OS keyring                                 Test    Sign in    Edit    Remove  │
╰───────────────────────────────────────────────────────────────────────────────────────────╯
```

`t` or **Test** reads the account, as `gofi source test` does. `enter` or **Sign in** [signs in again](#signing-in-again), `e` or **Edit** renames the source, and `x` or **Remove** removes it after you confirm. The player names the source `SoundCloud`.

## Signing in again

When SoundCloud no longer takes the account's sign-in, such as after you remove the app's access, the source asks to sign in again. In the TUI, **Sign in** on its card opens the dialog's sign-in step, titled `Sign in to SoundCloud`, with the app gofi keeps, and keeps the source, its name and its songs in the queue. With gofi closed:

```bash
gofi source edit SoundCloud --sign-in
```

It signs in as an add does, with the app gofi keeps, and keeps the source's place in the queue.

## Testing

```bash
gofi source test SoundCloud
```

It prints `SoundCloud works (nick, 5 playlists).`, counting Likes and Reposts. Unlike the other sources' tests, it renews the sign-in, which spends the stored refresh token, so it needs gofi to be closed: while gofi runs it prints `already running: a SoundCloud test renews its sign-in, so quit gofi first`.

## Removing

```bash
gofi source remove SoundCloud
```

It deletes the client, the secret and the refresh token from the secrets store, then the source, then its songs from the queue. To revoke gofi's access on SoundCloud too, remove the app's connection in your SoundCloud settings.
