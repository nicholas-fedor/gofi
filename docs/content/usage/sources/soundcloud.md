---
title: SoundCloud
description: Play your SoundCloud likes, reposts, and playlists through an app you register
weight: 6
---

gofi uses SoundCloud's official API with an app you register yourself. It also needs [ffmpeg](https://ffmpeg.org).

## Registering an App

1. Sign in to SoundCloud and open [soundcloud.com/you/apps](https://soundcloud.com/you/apps).
2. Register an app with a name and a short description.
3. Set its redirect URI to exactly `http://127.0.0.1:8765/callback`.
4. Wait for SoundCloud to approve the app.
5. Copy its client ID and client secret.

## Adding Your Account

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose **SoundCloud**.
4. Enter the client ID and the client secret.
5. Open the link and allow the app.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first.

```bash
gofi source add soundcloud
```

{{< /tab >}}
{{< /tabs >}}

### Signing In Over SSH

When your browser runs on another machine, the last page of the sign-in fails to load. Copy the address from the browser's address bar and paste it into gofi.

Do the same when another program uses port 8765.

## Signing In Again

Press `enter` on the source's card in the Sources view. You can also quit gofi and use the shell.

```bash
gofi source edit SoundCloud --sign-in
```

## Limits

- Tracks that SoundCloud offers only as a 30-second preview show `preview only` and do not play.
- Tracks blocked in your country show `unavailable`.
- Playlists are read-only.
- gofi keeps each playlist for 10 minutes. Press `ctrl+r` to read it again.
- SoundCloud allows an app 15,000 plays a day.
- `gofi source test SoundCloud` works only while gofi is closed.
