---
title: Scrobbling
description: Send your plays to ListenBrainz, Last.fm, and your music servers
weight: 43
---

A play counts after half the track or after 4 minutes. Podcast episodes and tracks under 30 seconds never count.

## ListenBrainz

{{< tabs >}}
{{< tab name="TUI" >}}

1. Copy your user token from [listenbrainz.org/settings](https://listenbrainz.org/settings/).
2. Press `,` and open **Scrobbling**.
3. Choose **Link…** next to ListenBrainz and paste the token.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. Copy your user token from [listenbrainz.org/settings](https://listenbrainz.org/settings/).

```bash
gofi scrobble listenbrainz login
```

{{< /tab >}}
{{< /tabs >}}

ListenBrainz also accepts radio plays. The station must send its songs as `Artist - Title`.

## Last.fm

{{< tabs >}}
{{< tab name="TUI" >}}

1. [Create an API account](https://www.last.fm/api/account/create) on Last.fm.
2. Press `,` and open **Scrobbling**.
3. Choose **Link…** next to Last.fm.
4. Enter the API key and the shared secret.
5. Open the link and allow gofi.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. [Create an API account](https://www.last.fm/api/account/create) on Last.fm.

```bash
gofi scrobble lastfm login
```

{{< /tab >}}
{{< /tabs >}}

## Music Servers

gofi reports plays of a server's tracks to that server. This needs no setup.

## Turning Scrobbling Off

```bash
gofi config set scrobble.listenbrainz false
gofi config set scrobble.lastfm false
gofi config set scrobble.servers false
```

**Unlink** in Settings › Scrobbling deletes a service's credentials and the plays waiting for it.

## Queued Plays

gofi queues the plays it cannot send and retries for 14 days. `gofi scrobble status` shows how many are waiting.

The Now Playing view marks each service's state for the current track:

| Mark | Means            |
|------|------------------|
| `●`  | Not counted yet  |
| `◐`  | Sending          |
| `✓`  | Sent             |
| `▲`  | Queued for later |
| `×`  | Refused          |
