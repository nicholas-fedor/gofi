---
title: Jellyfin
description: Add a Jellyfin server with Quick Connect or a password
weight: 3
---

## Adding the Server

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` for the Sources view.
2. Press `n`.
3. Choose **Jellyfin**.
4. Enter the server's address and press `enter`.
5. Approve the code in Jellyfin's Quick Connect within 5 minutes.

Choose **Use password** if Quick Connect is off on your server.

{{< /tab >}}
{{< tab name="Shell" >}}

Quit gofi first. Sign in with Quick Connect or with a password.

```bash
gofi source add jellyfin den https://jellyfin.example.com --quick-connect
gofi source add jellyfin den https://jellyfin.example.com --user you
```

{{< /tab >}}
{{< /tabs >}}

gofi stores an access token. It does not store your password.

## Signing In Again

{{< tabs >}}
{{< tab name="TUI" >}}

1. Press `7` and move to the server marked `sign in`.
2. Press `enter` and approve the new code.

{{< /tab >}}
{{< tab name="Shell" >}}

```bash
gofi source edit den --quick-connect
gofi source edit den --password
```

{{< /tab >}}
{{< /tabs >}}

## Revoking Access

Removing the server from gofi leaves gofi in Jellyfin's device list. Delete the device in Jellyfin to revoke its token.
