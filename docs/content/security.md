---
title: Security and privacy
description: Where gofi keeps credentials, what it never stores, the encrypted file, and plain http
weight: 10
---

gofi keeps every credential in your operating system's keyring, or in an encrypted file you choose, and nowhere else. [SECURITY.md](https://github.com/nicholas-fedor/gofi/blob/main/SECURITY.md) lists exactly what is stored for each service, and how to report a vulnerability.

## Where credentials live

| Store                      | Where                                                                                                                       |
|----------------------------|-----------------------------------------------------------------------------------------------------------------------------|
| The OS keyring, by default | The Secret Service (gnome-keyring, KWallet or KeePassXC) on Linux, the Keychain on macOS, the Credential Manager on Windows |
| An encrypted file          | `secrets.age` in the [data directory](/files/), encrypted with [age](https://age-encryption.org) under a passphrase         |

In the keyring, gofi's items belong to the service `gofi`, one item per credential field, and every keyring call gives up after 10 seconds.

`gofi auth status` shows which store is in use and whether it works, without unlocking the file:

```console
$ gofi auth status
backend  file
store    ~/.local/share/gofi/secrets.age (mode 0600)
```

When the keyring cannot be reached, it prints the store and then the reason, such as `gofi: secret store unavailable:` followed by what the keyring library reported, and exits with status 1.

gofi fails closed. When the chosen store does not answer, gofi refuses to save or read credentials, and the sources that need them stay disconnected. It never falls back to plaintext.

## Using the encrypted file

Choose the file with gofi closed:

```bash
gofi auth init --backend file
```

gofi asks for a new passphrase twice, creates `secrets.age` with mode 0600, and prints where credentials are now stored. `gofi auth init` on its own, or with `--backend keyring`, checks the keyring and switches back to it.

gofi asks for the passphrase on the terminal, never from a flag or an environment variable, and keeps the unlocked file in memory only for that run:

- When the TUI starts, before it takes over the terminal, if you have servers or a linked scrobbling service.
- During the TUI's add and sign-in flows, if the file is still locked, with three tries.
- For each command that needs credentials, such as `gofi source test` or `gofi scrobble lastfm login`.

A wrong passphrase gives `gofi: open secrets: wrong passphrase`. If the file is not unlocked when the TUI starts, your servers stay disconnected, and scrobbling to ListenBrainz and Last.fm waits until gofi starts again.

Switching stores does not move the credentials already saved, so the servers and services added before a switch need signing in again.

## Without a keyring

On a Linux system with no Secret Service running, such as a server or a minimal window manager session, the keyring cannot be reached. When the TUI needs to save a credential and finds no keyring, it opens the **No keyring available** dialog:

- **Encrypted file**: passphrase-protected (age), asked once per session. gofi sets up `secrets.age`, or unlocks the one you already have, and carries on.
- **Unlock a keyring, then retry**: start or unlock gnome-keyring, KWallet or KeePassXC, then try again.
- **Skip for now**: the source stays disconnected. `esc` skips too.

From the shell, `gofi auth init --backend file` does the same as the first choice.

## What gofi never stores

gofi keeps the least powerful credential each service offers, and never a password:

| Service             | Stored                                            |
|---------------------|---------------------------------------------------|
| Navidrome, Subsonic | A salted token, or an API key                     |
| Jellyfin            | An access token                                   |
| Plex                | The account token and the server's access token   |
| ListenBrainz        | Your user token                                   |
| Last.fm             | Your API key and shared secret, and a session key |

No credential is ever written to:

- **The database**, which holds the library, the queue, settings, stations, the scrobble queue, each source's name, URL and user name, and the user names of the linked scrobbling accounts. Do not put a password or token in a server URL, because the URL is saved as you typed it.
- **Settings or exports**. `gofi config export` writes settings only.
- **The log**. URLs in network errors lose their query string, fragment and user info before they are logged or shown, and the TUI's error toasts never show error text.
- **The remote control socket**, which carries playback, queue and settings commands only.
- **Command lines or environment variables**. No flag takes a credential, and gofi prompts for passwords, tokens and keys.
- **Saved stream URLs**. Credentials are added to each request as it is made.

One exception: `gofi scrobble lastfm login` prints the Last.fm approval link, which contains your API key, as Last.fm's sign-in requires. The shared secret is never printed.

## Plain http

Server URLs may use plain `http://`. gofi warns when you add a server at a plain `http://` address outside your private network, but does not stop you.

> [!WARNING]
> Over plain HTTP, credentials cross the network unencrypted: the Subsonic salted token in every request, and the Jellyfin and Plex tokens in request headers. Use `https://` for any server you reach over a network you do not trust.

gofi always verifies TLS certificates, and has no option to skip that. It uses proxies from the standard `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` variables.

For Plex, gofi asks plex.tv for the server's addresses, tries the `https` ones first, uses plain `http` only for private addresses, and never sends a token to a public `http` address. [Plex](/sources/plex/) has the details.

## Your files and your desktop

- gofi creates its data, config, cache, state and runtime directories readable by you only (mode 0700). Directories that already exist keep their permissions.
- The database and its backups, the log, the lock, `secrets.age`, the socket, exported settings and themes are readable by you only (mode 0600).
- The remote control socket refuses connections from other users on Linux and macOS.
- On Linux, the [MPRIS media controls](/desktop/) publish the current track's details, its file location and the location of its cached cover on your session bus, and [notifications](/desktop/#notifications) send the track's details to your notification server. Both stay on your own session.
