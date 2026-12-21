---
title: Plex
description: Link a Plex Media Server through plex.tv
weight: 4
---

## Linking a Server

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose **Plex**.
4. Open [plex.tv/link](https://plex.tv/link) on any device and enter the code.
5. Choose a server if your account has several.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. Then open the link the command prints. `--server` picks a server when your account has several.

```bash
gofi source add plex den
gofi source add plex den --server "Living Room"
```

{{< /tab >}}
{{< /tabs >}}

## Linking Again

Link again when the server's card reads `not linked` or the server's address changes. Press `e` on the card and choose **Link again**.

## How gofi Connects

gofi uses the first of these addresses that works:

1. `https` on your network
2. `https` from outside your network
3. `https` through Plex's relay
4. Plain `http` to a private or Tailscale IP address

It never sends your Plex token over plain `http` to a public address.

## Revoking Access

Removing the server from gofi leaves gofi in your Plex account. Remove it under **Authorized Devices** in your account settings.
