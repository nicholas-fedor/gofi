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

gofi fails closed. When the chosen store does not answer, it refuses to save or read credentials, and the source stays disconnected. It never falls back to plaintext. If the TUI finds no keyring, it offers to set up the encrypted file instead. `gofi auth status` shows which store is in use and whether it works, without unlocking the file.

Switching stores does not move the credentials already saved, so the sources added before a switch need signing in again.

## What gofi stores for each service

gofi keeps the least powerful credential each service offers, and never a password:

| Service             | Stored                                              | How it is obtained                                          |
|---------------------|-----------------------------------------------------|-------------------------------------------------------------|
| Navidrome, Subsonic | A random salt and the salted token, or an API key   | The password is turned into the token at once and discarded |
| Jellyfin            | An access token                                     | Traded for your password or a Quick Connect approval        |
| Plex                | The account token and the server's access token     | Approved on plex.tv, so gofi never sees a password          |
| ListenBrainz        | Your user token                                     | Pasted from listenbrainz.org/settings                       |
| Last.fm             | Your API key and shared secret, and the session key | From your own API account, then approved on last.fm         |

A Subsonic salt and token let anyone who holds them sign in to that server as you, so gofi stores them like a password.

## What never holds a credential

- **The database** (`gofi.db`) holds the library, the queue, settings, stations, the scrobble queue, each source's name, URL and user name, and the user names of the linked scrobbling accounts. For a credential it holds only the field names, never the values. The URL is saved as you typed it, so do not put a user name, password or token in a server URL.
- **Settings and exports.** `gofi config export` writes settings only.
- **Logs.** URLs in network errors lose their query string, fragment and user info before they are logged or shown.
- **The remote control socket**, which carries playback, queue and settings commands.
- **Command lines and environment variables.** No flag takes a credential. gofi prompts for passwords, tokens and keys.
- **Stored stream URLs.** Credentials are added to each request as it is made, so no saved queue entry or URL carries one.

One exception: `gofi scrobble lastfm login` prints the Last.fm approval link, which contains your API key, as Last.fm's sign-in requires. The shared secret is never printed.

## Local files

- gofi creates its data, config, cache, state and runtime directories readable by you only (mode 0700). Directories that already exist keep their permissions.
- The log, the instance lock, `secrets.age`, the socket, exported settings and themes, and imported themes are created with mode 0600. So are the database, the files SQLite keeps beside it, and the backups taken before a migration. Each time gofi opens the database to change it, it makes those files readable by you only, if they are not already.
- The remote control socket lives in `$XDG_RUNTIME_DIR/gofi`. On Linux and macOS, gofi also refuses connections from other users by checking the peer's user ID. Elsewhere it relies on the directory's permissions.

## Network

- TLS certificates are always verified, and there is no option to skip that. Proxies from the standard `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` variables are used.
- Server URLs may use plain `http://`. Over plain HTTP, credentials cross the network unencrypted: the Subsonic salt and token in every request, and the Jellyfin and Plex tokens in request headers. Use `https://` for any server you reach over a network you do not trust.
- To find a Plex server, gofi asks plex.tv for the server's addresses and sends the server's access token to each one, to see which answers as that server. These can include local and plain HTTP addresses that plex.tv lists. Requests to plex.tv and to the Plex server follow redirects only on the same host, and never from HTTPS to HTTP.

## Releases

Release builds run in this repository's GitHub Actions. Each release publishes `checksums.txt` with a Sigstore keyless signature bundle, a build provenance attestation for every file it lists, and SPDX software bills of materials. The [README](README.md#verify-a-download) shows how to verify a download.
