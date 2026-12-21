---
title: Navidrome and Subsonic
description: Add a Navidrome or other Subsonic-compatible server
weight: 2
---

gofi works with [Navidrome](https://www.navidrome.org) and other servers that support the Subsonic API.

## Adding the Server

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose **Navidrome / Subsonic**.
4. Enter the server's address, your username, and your password. If your server has API keys, choose **Use API key** instead.
5. Choose **Test** to check the connection.
6. Choose **Add source**.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. Sign in with a password or with an API key.

```bash
gofi source add subsonic home https://music.example.com --user you
gofi source add subsonic home https://music.example.com --api-key
```

{{< /tab >}}
{{< /tabs >}}

gofi stores a salted token. It does not store your password.

## Changing the Password

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` and move to the server marked `sign in`.
2. Press `enter` and type the new password.

{{< /tab >}}
{{< tab name="Shell" >}}

```bash
gofi source edit home --password
```

{{< /tab >}}
{{< /tabs >}}

## Limits

The Tracks view and ReplayGain need a server with OpenSubsonic support. Navidrome has it. See [Server Comparison](../#server-comparison).
