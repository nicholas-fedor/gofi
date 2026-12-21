---
title: Credentials
description: Where gofi stores your sign-ins
weight: 34
---

gofi stores credentials in your system's keyring or in an [encrypted file](#encrypted-file). It refuses to store them anywhere else.

[SECURITY.md](https://github.com/nicholas-fedor/gofi/blob/main/SECURITY.md) has the full details and explains how to report a vulnerability.

## What Is Stored

| Service             | Stored                                                                                  |
|---------------------|-----------------------------------------------------------------------------------------|
| Navidrome, Subsonic | A salted token or an API key                                                            |
| Jellyfin            | An access token                                                                         |
| Plex                | The account token and the server's token                                                |
| YouTube             | Your Google client ID and secret with a refresh token. Nothing without a Google account |
| SoundCloud          | Your app's client ID and secret with a refresh token                                    |
| ListenBrainz        | Your user token                                                                         |
| Last.fm             | Your API key and shared secret with a session key                                       |
| Private podcasts    | The feed's address                                                                      |

gofi never stores a password for any of these services. Credentials never go into the database, the log, or an exported settings file.

`gofi auth status` shows which store is in use and whether it works.

## Encrypted File

On a system without a keyring, gofi can store credentials in a file protected by a passphrase.

```bash
gofi auth init --backend file
```

- gofi asks for the passphrase each time it starts.
- `gofi auth init --backend keyring` switches back to the keyring.
- Credentials do not move between the two. Sign in to your sources again after a switch.

## Plain HTTP

> [!WARNING]
> Over plain `http://`, anyone on the network can read the token gofi sends to your server. Use `https://` for a server outside your home network.

- gofi always verifies TLS certificates. To use a self-signed one, add it to your system's trusted certificates.
- gofi refuses a redirect to another host or port. Add the server at the address it redirects to.
