---
title: Security and privacy
description: Where gofi keeps credentials, what it never stores, the encrypted file, plain http, and what radio-browser.info sees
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
| YouTube             | Nothing with no account or with your browser's cookies, which yt-dlp reads itself. With a Google account, your OAuth client's ID and secret, and a refresh token |

No credential is ever written to:

- **The database**, which holds the library, the queue, settings, stations, the scrobble queue, each source's name, URL and user name, and the user names of the linked scrobbling accounts. It also keeps what a server told gofi that is not a credential, such as a Jellyfin server's device ID for gofi or a Plex server's machine ID, and the radio-browser.info ID of a station added from there. Do not put a password or token in a Navidrome, Subsonic or Jellyfin URL, because the URL is saved as you typed it. A Plex server's URL is the address gofi chose.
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

For Plex, gofi asks plex.tv for the server's addresses, tries the `https` ones first, and uses plain `http` only for a private, loopback, link-local or Tailscale IP address, never a host name. It never sends a Plex token over plain `http` to any other address. [Plex](/sources/plex/) has the details.

Every client that carries a credential, for Navidrome and Subsonic, Jellyfin, Plex, ListenBrainz and Last.fm, follows a redirect only to the same host and port, and never from `https` to `http`. gofi refuses any other redirect before it sends anything. A server that redirects to another port, such as Jellyfin moving from 8096 to 8920 when it requires `https`, is refused with an error naming the address, so you can add the server at that address instead.

While gofi waits for a Jellyfin Quick Connect approval, it sends the Quick Connect secret to the server in a query string, as Jellyfin's API asks. gofi strips query strings from the errors it logs or shows, but a proxy in front of the server, or the server itself, may log the secret.

## Your files and your desktop

- gofi creates its data, config, cache, state and runtime directories readable by you only (mode 0700). Directories that already exist keep their permissions.
- The database and its backups, the log, the lock, `secrets.age`, the socket, exported settings and themes are readable by you only (mode 0600).
- The remote control socket refuses connections from other users on Linux and macOS. Other systems, such as Windows and the BSDs, have no such check, and rely on the socket's permissions and its directory's alone.
- On Linux, the [MPRIS media controls](/desktop/) publish the current track's details on your session bus, with a local file's location and the cover gofi cached for the track as `file://` URLs, and [notifications](/desktop/#notifications) send the track's details to your notification server. Both stay on your own session.

## radio-browser.info

`gofi radio search` and `gofi radio browse` send your words and flags to [radio-browser.info](https://www.radio-browser.info), and `gofi radio add --from-browser` asks it for the station you picked. In the TUI, the Radio view's [Browse](/tui/radio/#browse) asks it for stations as it opens and as you search, filter and scroll, and for its tag, country and language lists. Each request names gofi and its version as its User-Agent.

The running gofi tells radio-browser.info each time a station from it starts playing, as the directory asks of every app, so that popular stations rank higher. That is a station you added from it, or one you played from Browse while that gofi runs. The request names the station and comes from your address, so radio-browser.info learns which of its stations you play. Stations you add by their URL or import from a playlist never contact it, unless you also added the same stream from radio-browser.info. A gofi that never opens Browse and plays no station from the directory never contacts it at all. No setting turns these requests off, so add a station by its stream URL, and play it from your stations rather than from Browse, to keep its plays to yourself. See [What radio-browser.info sees](/sources/radio/#what-radio-browserinfo-sees).
