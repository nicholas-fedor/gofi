# Security Policy

## Supported Versions

Security fixes go into the latest release.

## Reporting a Vulnerability

Report it privately through [GitHub Security Advisories](https://github.com/nicholas-fedor/gofi/security/advisories/new). Please do not open a public issue for a vulnerability.

Include the output of `gofi version --verbose`, your operating system, and the steps that show the problem. Leave real credentials out of the report.

## Where Credentials Live

gofi keeps credentials in one of two stores, and nowhere else:

- **The OS keyring**, the default: the Secret Service (such as gnome-keyring, KWallet, or KeePassXC) on Linux, the Keychain on macOS, and the Credential Manager on Windows. Items belong to the service `gofi`, one item per credential field, and every keyring call times out after 10 seconds.
- **An encrypted file**, if you choose it with `gofi auth init --backend file`: `secrets.age` in the data directory, encrypted with [age](https://age-encryption.org) under a passphrase (scrypt). gofi asks for the passphrase on the terminal, never from a flag or an environment variable, and keeps the unlocked file in memory only for that run.

gofi fails closed. When the chosen store does not answer, it refuses to save or read credentials, and the source remains disconnected. It never falls back to plaintext. If the TUI finds no keyring when you add a server or sign in to one again, it offers to set up the encrypted file instead. `gofi auth status` shows which store is in use and whether it works, without unlocking the file.

Switching stores does not move the credentials already saved. The sources added before a switch need signing in again.

## What gofi Stores for Each Service

gofi keeps the least powerful credential each service offers, and never a password:

| Service             | Stored                                                                                  | How it is obtained                                                                                                                                                |
|---------------------|-----------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Navidrome, Subsonic | A random salt and the salted token, or an API key                                       | The password is turned into the token at once and discarded. An API key is typed into the add dialog, or at the prompt `gofi source add subsonic --api-key` shows |
| Jellyfin            | An access token                                                                         | Traded for your password or a Quick Connect approval                                                                                                              |
| Plex                | The account token and the server's access token                                         | Approved on plex.tv, so gofi never sees a password                                                                                                                |
| YouTube             | Nothing, or with a Google account your OAuth client's ID and secret and a refresh token | Browser cookies stay in the browser, and yt-dlp reads them itself. A Google account is approved at google.com/device                                              |
| SoundCloud          | Your app's client ID and secret, and a refresh token                                    | Your own app, approved on soundcloud.com in your browser                                                                                                          |
| ListenBrainz        | Your user token                                                                         | Pasted from listenbrainz.org/settings into the Link ListenBrainz dialog or `gofi scrobble listenbrainz login`                                                     |
| Last.fm             | Your API key and shared secret, and the session key                                     | From your own API account, typed into the Link Last.fm dialog or `gofi scrobble lastfm login`, then approved on last.fm                                           |
| Private podcasts    | Each private feed's full URL, as one item                                               | Typed at the prompt of `gofi podcast add -`, or read from the OPML list `gofi podcast import` reads                                                               |

A Subsonic salt and token let anyone who holds them sign in to that server as you, so gofi stores them like a password. Keys, secrets, and tokens are typed into a dialog's masked field or at a terminal prompt, never given as a flag.

## Private Podcast Feeds

A private podcast feed's URL is itself the credential: a token in its query string, as Patreon's and Supercast's feeds have, a user name and password before the host, or a token in its path, as Substack's private feeds have. gofi treats a feed as private when its URL has a user name or a query string, or when you add it with `gofi podcast add - --private`. The URL is the only credential such a feed offers, so gofi stores the whole URL, a password before the host included.

- The full URL is one item in the secrets store, `podcast/<id>/feed`, and nowhere else. The database keeps the URL without its user info and query string, or only its scheme and host for a feed added with `--private`, followed by a fragment of 16 hex digits of the full URL's SHA-256, which tells two such feeds apart and reveals nothing of the token. `gofi podcast list` shows that address.
- The database keeps no other address from a private feed: not its episodes' audio, which often has the same token in its address, and not its cover art. gofi finds each episode by its GUID in a fresh fetch of the feed when it plays, and keeps the addresses in memory for that run. An episode whose GUID is itself an address keeps a hash of it instead. Episodes keep their titles, dates, and lengths, and how far you played them.
- `gofi podcast add -` asks for the URL on the terminal without echo, so it never appears in your shell history or another user's process list. `gofi podcast add URL` refuses a private URL, and says to use `gofi podcast add -`, without repeating the URL.
- With no secrets store available, gofi refuses to add a private feed, and never keeps its URL in the database instead.
- A private feed's URL never crosses the remote control socket. While gofi runs, `gofi podcast add -` and `gofi podcast import` refuse private feeds, and say to quit gofi first. A name that is a private URL, given to `gofi podcast play`, `refresh`, or `remove`, is sent as the address the database keeps.
- `gofi podcast import` keeps a private feed from an OPML list the same way. `gofi podcast export` leaves the private feeds out of the list and says how many it left out. `--with-credentials` writes them too, with their full URLs, and the file then contains those credentials, yours to keep safe.
- Errors and logs show a private feed's address as the database keeps it, without the fragment. For its audio and cover art they show the scheme and host alone.
- gofi fetches a private feed, its audio, and its cover art with a client that sends no `Referer` header on a redirect, which would otherwise carry the URL and its query string to the next server, and that refuses a redirect from `https` to `http`.

Before gofi kept private feeds this way, the database stored their full URLs and their episodes' audio URLs. When gofi starts, and when a podcast command that changes the podcasts runs without it, gofi moves each such URL to the secrets store, keeps only the address above, clears the episodes' audio URLs, rewrites those rows with SQLite's `secure_delete` on, and then rebuilds the database file and truncates its write-ahead log. The old values are then gone from the file. With no secrets store, the rows stay as they were and keep working, gofi logs or prints how many there are, without their URLs, and tries again the next time. The backups gofi takes before each migration, the `gofi.db.v<N>-<time>.bak` files beside the database, are copies of the database as it was. The ones taken before the move still contain those URLs, including the one taken before the migration that adds private feeds. gofi never deletes your backups. Delete the ones you no longer need yourself, and change the feed's token with its publisher if a backup has left your machine.

## What Never Holds a Credential

- **The database** (`gofi.db`) holds the library, the queue, settings, stations, the scrobble queue, the podcasts and their episodes with how far you played each, each source's name, URL, and user name, and the user names of the linked scrobbling accounts. It also holds what a server told gofi that is not a credential: the server's software, a Jellyfin server's ID for your user and the device ID gofi signed in as, and a Plex server's machine ID and the client ID gofi linked as. A station added from radio-browser.info keeps the directory's ID for it and its homepage. For a credential the database stores only the field names, never the values. A Navidrome, Subsonic, or Jellyfin URL is saved as you typed it, so do not put a user name, password, or token in a server URL. A Plex server's URL is the address gofi chose. A public podcast feed's URL, and its episodes' audio URLs, are saved as the feed gives them, while a private feed's are not saved at all, as [Private podcast feeds](#private-podcast-feeds) describes.
- **Settings and exports.** `gofi config export` writes settings only. `gofi podcast export` leaves the private feeds out unless you pass `--with-credentials`.
- **Logs.** URLs in network errors lose their query string, fragment, and user info before they are logged or shown, and a private podcast feed's errors show no more than the address the database keeps.
- **The remote control socket**, which takes playback, queue, settings, and podcast commands, but never a private podcast feed's URL.
- **Command lines and environment variables.** No flag takes a credential. gofi prompts for passwords, tokens, keys, and private feed URLs.
- **Stored stream URLs.** Credentials are added to each request as it is made, so no saved queue entry or URL carries one. A podcast episode in the queue is saved by its ID.

One exception: `gofi scrobble lastfm login` prints the Last.fm approval link, which contains your API key, as Last.fm's sign-in requires. The shared secret is never printed.

## Local Files

- gofi creates its data, config, cache, state, and runtime directories readable by you only (mode 0700). Directories that already exist keep their permissions.
- The log, the instance lock, `secrets.age`, the socket, exported settings, themes, and podcast lists, imported themes and the radio-browser.info search cache `radio-search.json` are created with mode 0600. The same mode applies to the database, the files SQLite keeps beside it, and the backups taken before a migration. Each time gofi opens the database to change it, it makes those files readable by you only, if they are not already.
- The remote control socket is in `$XDG_RUNTIME_DIR/gofi`. On Linux and macOS, gofi also refuses connections from other users by checking the peer's user ID. Other systems, such as Windows and the BSDs, get no peer check, so there only the permissions of the socket and its directory keep other users out.

## Network

- TLS certificates are always verified, and there is no option to skip that. Proxies from the standard `HTTPS_PROXY`, `HTTP_PROXY`, and `NO_PROXY` variables are used.
- Server URLs may use plain `http://`. Over plain HTTP, credentials cross the network unencrypted: the Subsonic salt and token in every request, and the Jellyfin and Plex tokens in request headers. Use `https://` for any server you reach over a network you do not trust.
- While it waits for a Jellyfin Quick Connect approval, gofi sends the Quick Connect secret to the server in a query string, as Jellyfin's API asks. gofi strips query strings from the errors it logs or shows, but a proxy or the server itself may log the secret. Once approved, the secret is traded for the access token in a request body.
- To find a Plex server, gofi asks plex.tv for the server's addresses and sends the server's access token to each address that qualifies, to see which answers as that server. Every `https` address qualifies. A plain `http` one qualifies only when it is a private, loopback, link-local, or Tailscale (100.64.0.0/10) IP address, never a host name or Plex's relay, and only when the server does not require secure connections. gofi never sends a Plex token over plain HTTP to any other address.
- Every client that sends a credential (Navidrome, Subsonic, Jellyfin, Plex, plex.tv, ListenBrainz, and Last.fm) follows a redirect only to the same host and port, and never from HTTPS to HTTP. gofi refuses any other redirect before it sends anything, so a token, a password, or a query-string credential is never sent to another server.

## Desktop and radio-browser.info

- On Linux, the MPRIS media controls publish the current track's details on your session bus: a local file's location as a `file://` URL, and the cover gofi cached for a local or server track as a `file://` URL to that file. Desktop notifications send the title, artist, album, and year to your notification server. Both stay on your own session.
- `gofi radio search` and `gofi radio browse` send your search words and filters to radio-browser.info, and `gofi radio add --from-browser` asks it for the station you picked. Each request names gofi and its version as its User-Agent.
- Each time a station you added from radio-browser.info starts playing, or one you play straight from the Radio view's Browse, the running gofi sends radio-browser.info that station's ID, as the directory asks every app to, so that popular stations rank higher. The request comes from your address, so radio-browser.info learns which of its stations you play, and when. A station you added by its URL never sends this, unless you also added the same stream from radio-browser.info. `gofi config set radio.report_clicks false` turns it off, at once.

## Releases

Release builds run in this repository's GitHub Actions. Each release publishes `checksums.txt` with a Sigstore keyless signature bundle, a build provenance attestation for every file it lists, and SPDX software bills of materials. The [README](README.md#verify-a-download) shows how to verify a download.
