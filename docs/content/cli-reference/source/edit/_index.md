---
title: "gofi source edit"
linkTitle: "edit"
description: "Rename a source, or change its address or how it signs in"
type: docs
---

Rename a source, or change its address or how it signs in

Rename a source, or change its address or how it signs in. The source keeps its songs in the queue and in playlists. Nothing is stored unless the server accepts the new details.

A Subsonic server takes --url, --user and --password, which asks for the password on the terminal and keeps only a new salted token. Without --password, its stored token signs in at the new address. A Jellyfin server keeps its token for a new --url, and signs in again with --password or --quick-connect, which a new --user needs. A Plex server takes --name alone, and signs in again from gofi's Sources view.

A YouTube source reads a browser's cookies, a Google account, or both. --cookies-from-browser and --google turn a way on, --no-cookies and --no-google turn it off, and a way no flag names stays as it is. --no-account turns both off. A Google account turned off keeps its client and refresh token in the secrets store, and --google turns it on again with them, without signing in. --google on a source that keeps no Google sign-in signs in, and --sign-in signs in to Google again with the client it keeps. --forget-google turns it off and deletes its client and refresh token.

A SoundCloud source signs in again with --sign-in, with the app it keeps, as gofi source add soundcloud signs in.

## Usage

```text
gofi source edit NAME [flags]
```

## Examples

```bash
gofi source edit home --name den
gofi source edit den --url https://music.example.com --password
gofi source edit YouTube --cookies-from-browser zen
gofi source edit YouTube --cookies-from-browser brave:"Profile 1" --google
gofi source edit YouTube --no-google
gofi source edit YouTube --forget-google
gofi source edit YouTube --no-account
gofi source edit YouTube --sign-in
gofi source edit SoundCloud --sign-in
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--cookies-from-browser` | string | | Have a YouTube source read your YouTube session from a browser, as BROWSER[:PROFILE] |
| `--forget-google` | bool | | Have a YouTube source leave its Google account, deleting its client and refresh token |
| `--google` | bool | | Have a YouTube source list your playlists through a Google account, keeping its cookies, with the sign-in it kept or a new one when it keeps none |
| `--name` | string | | New name for the source |
| `--no-account` | bool | | Have a YouTube source read YouTube as an anonymous viewer, keeping a Google sign-in unless --forget-google |
| `--no-cookies` | bool | | Have a YouTube source stop reading a browser's cookies, keeping its Google account |
| `--no-google` | bool | | Have a YouTube source stop using its Google account, keeping its client and refresh token for --google |
| `--password` | bool | | Ask for a new password on the terminal, for Subsonic and Jellyfin servers |
| `--quick-connect` | bool | | Sign in to a Jellyfin server again with a code you approve in its Quick Connect |
| `--sign-in` | bool | | Sign a YouTube source in to Google again, or a SoundCloud source in again, with the client or app it keeps |
| `--url` | string | | New server address, for Subsonic and Jellyfin servers |
| `-u`, `--user` | string | | New account name on the server, for Subsonic and Jellyfin servers |

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
