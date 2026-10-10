# Security policy

## Supported versions

Security fixes go into the latest release.

## Reporting a vulnerability

Report it privately through [GitHub Security Advisories](https://github.com/nicholas-fedor/gofi/security/advisories/new). Please do not open a public issue for a vulnerability.

Include the output of `gofi version --verbose`, your operating system, and the steps that show the problem. Leave real credentials out of the report.

## Where credentials live

gofi keeps credentials in one of two stores, and nowhere else:

- **The OS keyring**, the default: the Secret Service (such as gnome-keyring, KWallet or KeePassXC) on Linux, the Keychain on macOS, and the Credential Manager on Windows. Items belong to the service `gofi`, one item per credential field, and every keyring call times out after 10 seconds.
- **An encrypted file**, if you choose it with `gofi auth init --backend file`: `secrets.age` in the data directory, encrypted with [age](https://age-encryption.org) under a passphrase (scrypt). gofi asks for the passphrase on the terminal, never from a flag or an environment variable, and keeps the unlocked file in memory only for that run.

gofi fails closed. When the chosen store does not answer, it refuses to save or read credentials, and the source stays disconnected. It never falls back to plaintext. If the TUI finds no keyring when you add a server or sign in to one again, it offers to set up the encrypted file instead. `gofi auth status` shows which store is in use and whether it works, without unlocking the file.

Switching stores does not move the credentials already saved, so the sources added before a switch need signing in again.

## What gofi stores for each service

gofi keeps the least powerful credential each service offers, and never a password:

| Service             | Stored                                              | How it is obtained                                                                                                           |
|---------------------|-----------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------|
| Navidrome, Subsonic | A random salt and the salted token, or an API key   | The password is turned into the token at once and discarded. An API key comes only from `gofi source add subsonic --api-key` |
| Jellyfin            | An access token                                     | Traded for your password or a Quick Connect approval                                                                         |
| Plex                | The account token and the server's access token     | Approved on plex.tv, so gofi never sees a password                                                                           |
| ListenBrainz        | Your user token                                     | Pasted from listenbrainz.org/settings into `gofi scrobble listenbrainz login`                                                |
| Last.fm             | Your API key and shared secret, and the session key | From your own API account, typed into `gofi scrobble lastfm login`, then approved on last.fm                                 |

A Subsonic salt and token let anyone who holds them sign in to that server as you, so gofi stores them like a password. API keys and tokens are entered only from the command line, at a prompt. The TUI signs in to Navidrome and Subsonic with a password, and has no scrobbling sign-in.

## What never holds a credential

- **The database** (`gofi.db`) holds the library, the queue, settings, stations, the scrobble queue, each source's name, URL and user name, and the user names of the linked scrobbling accounts. It also holds what a server told gofi that is not a credential: the server's software, a Jellyfin server's ID for your user and the device ID gofi signed in as, and a Plex server's machine ID and the client ID gofi linked as. A station added from radio-browser.info keeps the directory's ID for it and its homepage. For a credential the database holds only the field names, never the values. A Navidrome, Subsonic or Jellyfin URL is saved as you typed it, so do not put a user name, password or token in a server URL. A Plex server's URL is the address gofi chose.
- **Settings and exports.** `gofi config export` writes settings only.
- **Logs.** URLs in network errors lose their query string, fragment and user info before they are logged or shown.
- **The remote control socket**, which carries playback, queue and settings commands.
- **Command lines and environment variables.** No flag takes a credential. gofi prompts for passwords, tokens and keys.
- **Stored stream URLs.** Credentials are added to each request as it is made, so no saved queue entry or URL carries one.

One exception: `gofi scrobble lastfm login` prints the Last.fm approval link, which contains your API key, as Last.fm's sign-in requires. The shared secret is never printed.

## Local files

- gofi creates its data, config, cache, state and runtime directories readable by you only (mode 0700). Directories that already exist keep their permissions.
- The log, the instance lock, `secrets.age`, the socket, exported settings and themes, imported themes and the radio-browser.info search cache `radio-search.json` are created with mode 0600. So are the database, the files SQLite keeps beside it, and the backups taken before a migration. Each time gofi opens the database to change it, it makes those files readable by you only, if they are not already.
- The remote control socket lives in `$XDG_RUNTIME_DIR/gofi`. On Linux and macOS, gofi also refuses connections from other users by checking the peer's user ID. Other systems, such as Windows and the BSDs, get no peer check, so there only the permissions of the socket and its directory keep other users out.

## Network

- TLS certificates are always verified, and there is no option to skip that. Proxies from the standard `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` variables are used.
- Server URLs may use plain `http://`. Over plain HTTP, credentials cross the network unencrypted: the Subsonic salt and token in every request, and the Jellyfin and Plex tokens in request headers. Use `https://` for any server you reach over a network you do not trust.
- While it waits for a Jellyfin Quick Connect approval, gofi sends the Quick Connect secret to the server in a query string, as Jellyfin's API asks. gofi strips query strings from the errors it logs or shows, but a proxy or the server itself may log the secret. Once approved, the secret is traded for the access token in a request body.
- To find a Plex server, gofi asks plex.tv for the server's addresses and sends the server's access token to each address that qualifies, to see which answers as that server. Every `https` address qualifies. A plain `http` one qualifies only when it is a private, loopback, link-local or Tailscale (100.64.0.0/10) IP address, never a host name or Plex's relay, and only when the server does not require secure connections. gofi never sends a Plex token over plain HTTP to any other address.
- Every client that carries a credential (Navidrome and Subsonic, Jellyfin, Plex and plex.tv, ListenBrainz and Last.fm) follows a redirect only to the same host and port, and never from HTTPS to HTTP. gofi refuses any other redirect before it sends anything, so a token, a password or a query-string credential never reaches another server.

## Desktop and radio-browser.info

- On Linux, the MPRIS media controls publish the current track's details on your session bus: a local file's location as a `file://` URL, and the cover gofi cached for a local or server track as a `file://` URL to that file. Desktop notifications send the title, artist, album and year to your notification server. Both stay on your own session.
- `gofi radio search` and `gofi radio browse` send your search words and filters to radio-browser.info, and `gofi radio add --from-browser` asks it for the station you picked. Each request names gofi and its version as its User-Agent.
- Each time a station you added from radio-browser.info starts playing, the running gofi sends radio-browser.info that station's ID, as the directory asks every app to, so that popular stations rank higher. The request comes from your address, so radio-browser.info learns which of its stations you play, and when. A station you added by its URL never sends this, unless you also added the same stream from radio-browser.info. No setting turns it off.

## Releases

Release builds run in this repository's GitHub Actions. Each release publishes `checksums.txt` with a Sigstore keyless signature bundle, a build provenance attestation for every file it lists, and SPDX software bills of materials. The [README](README.md#verify-a-download) shows how to verify a download.
