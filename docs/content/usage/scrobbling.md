---
title: Scrobbling
description: Send your plays to ListenBrainz, Last.fm with your own API key, and your music servers, with an offline queue
weight: 5
---

gofi reports what you play to [ListenBrainz](https://listenbrainz.org), to [Last.fm](https://www.last.fm) and to the music servers your songs come from. Plays that cannot go out wait in a queue and are sent later.

## When a Play Counts

A play counts once it has played for 30 seconds, and for half the track or 4 minutes, whichever comes first. Paused time and the parts you seek past do not count. Tracks shorter than 30 seconds never count, and a track of unknown length counts after 4 minutes. Seeking back to the first 5 seconds after a play has counted starts a new play.

A [podcast](../../sources/podcasts/) episode is not a music play, so no service hears of it, your music servers included.

When a track starts, gofi also tells each service what is playing now. That report is never queued.

## ListenBrainz

Copy your user token from [listenbrainz.org/settings](https://listenbrainz.org/settings/), then link it [from the TUI](#from-the-tui), or, with gofi closed:

```bash
gofi scrobble listenbrainz login
```

gofi asks for the token on the terminal without echoing it, checks it with ListenBrainz, and prints `Linked ListenBrainz as <user>.` The token goes to your [secrets store](../../reference/security/), never the database.

ListenBrainz also takes plays from internet radio: each song a station names in its stream, in the form `Artist - Title`, counts once it has played for 30 seconds before the next one, or after 4 minutes.

## Last.fm

gofi signs in to Last.fm with an API account of your own. Create one at [last.fm/api/account/create](https://www.last.fm/api/account/create), then link it [from the TUI](#from-the-tui), or, with gofi closed:

```bash
gofi scrobble lastfm login
```

1. gofi asks for the account's API key and shared secret, without echoing them.
2. It prints a last.fm link. Open it and allow gofi to scrobble.
3. gofi waits for you there, asking Last.fm every 2 seconds for up to an hour. Once you allow gofi, it fetches a session key and prints `Linked Last.fm as <user>.`

The API key, the shared secret and the session key go to your secrets store. The link contains your API key, as Last.fm's sign-in requires, but never the shared secret. Last.fm does not take radio plays.

## From the TUI

[Settings › Scrobbling](../tui/settings/#scrobbling) links both services while gofi runs: press `,`, then `esc`, `↓` twice and `enter`. Each service's row reads `✓ linked as <user> · 0 queued` with **Unlink**, or `not linked` with **Link…**, and its **Send plays** row turns its [setting](#turning-services-off) on and off. **Music servers** turns `scrobble.servers` on and off.

- **ListenBrainz**: **Link…** opens the Link ListenBrainz dialog. Paste or type your user token and press **Link**. gofi checks the token with ListenBrainz and stores it, as `gofi scrobble listenbrainz login` does. A token ListenBrainz refuses reads `ListenBrainz refused the token`.
- **Last.fm**: **Link…** opens the Link Last.fm dialog. Enter your API key and shared secret and press **Continue**. The dialog then reads `Open last.fm/api/auth and allow gofi to scrobble.` and waits for you, asking Last.fm every 2 seconds for up to an hour. **Copy link** copies the page's link, which contains your API key, to the clipboard through the terminal. Once you allow gofi there, the dialog reads `✓ Linked as <user>`, and **Done** closes it. An API account Last.fm refuses reads `Wrong API key or shared secret`, and a wait that runs out reads `Last.fm did not allow gofi in time`.
- **Unlink** asks first, naming the queued plays it drops, then removes the service's credentials, its link and the plays waiting for it, as `gofi scrobble logout` does.

The fields show a bullet for each character, and gofi wipes them once the link takes what they hold. The credentials go only to your secrets store, never to the screen, the log or the database. When the secrets file is locked, or no keyring answers, gofi asks first, as it does before a server sign-in. With the encrypted secrets file, a service linked here while gofi did not unlock the file at start keeps its plays in the queue until gofi starts again.

## Your Music Servers

Songs from Navidrome and other Subsonic servers, Jellyfin and Plex are reported to the server they come from, as the servers' own players do, so the server's play counts and recently played lists are up to date. This needs no sign-in beyond the server's own, and it is on from the start:

| Server              | Now playing          | Play          |
|---------------------|----------------------|---------------|
| Navidrome, Subsonic | A now playing report | A scrobble    |
| Jellyfin            | Playback progress    | Marked played |
| Plex                | Timeline updates     | A scrobble    |

Jellyfin and Plex also hear when playback stops.

## Turning Services Off

Each service has a setting, on by default. ListenBrainz and Last.fm report nothing until they are linked, whatever the setting says:

```bash
gofi config set scrobble.listenbrainz false
gofi config set scrobble.lastfm false
gofi config set scrobble.servers false
```

The settings apply at once, also in a running gofi.

## The Offline Queue

A play that cannot be sent, because you are offline or a service is down, waits in the database and is retried after a minute, then after twice as long each time, up to once an hour. gofi sends the queued plays in batches, up to 1,000 at a time to ListenBrainz and 50 to Last.fm. A music server hears of each play in a call of its own. gofi drops plays older than 14 days. A play a service refuses outright, such as one it calls invalid, is dropped rather than retried. When gofi quits, it queues the plays that counted but were not sent yet.

When a service refuses the sign-in, such as a ListenBrainz token you revoked, gofi stops calling it and keeps its plays queued. A warning toast says so, such as **ListenBrainz refused the sign-in** with **Open Settings › Scrobbling to sign in again**. Settings › Scrobbling then reads **▲ sign in again as \<user\>** with **Link…**, and `gofi scrobble status` reads `sign in again as <user>`. Link the service again, and gofi sends the waiting plays with the next track.

While plays wait, the TUI shows a toast once per stretch of failures, such as **3 scrobbles queued** with **Sent when Last.fm is reachable**.

## The Scrobble Row

The [Now playing view](../tui/now-playing/) has a Scrobble row with a mark for each linked service:

| Mark | Means                    |
|------|--------------------------|
| `●`  | Playing, not counted yet |
| `◐`  | Counted, being sent      |
| `✓`  | Sent                     |
| `▲`  | Queued after a failure   |
| `×`  | Refused by the service   |

## Status

`gofi scrobble status` shows which services are linked, whether each is on, and how many plays wait for each. It reads the database alongside a running gofi too:

```console
$ gofi scrobble status
listenbrainz  not linked                 on  0 queued
lastfm        not linked                 on  0 queued
servers       each server's own sign-in  on  0 queued
```

A linked service reads `linked as <user>`.

## Logging Out

```bash
gofi scrobble logout listenbrainz
gofi scrobble logout lastfm
```

Logging out removes the service's credentials from the secrets store and drops the plays waiting for it. Like `login`, `logout` changes credentials, so it needs gofi to be closed. While gofi runs, these commands print `gofi: scrobble: already running (data directory ...)`, and **Unlink** in [Settings](#from-the-tui) does the same in the running gofi.
