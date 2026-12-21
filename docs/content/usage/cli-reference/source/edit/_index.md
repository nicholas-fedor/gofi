---
title: "gofi source edit"
linkTitle: "edit"
description: "Rename a source or change its address or sign-in"
type: docs
---

Rename a source or change its address or sign-in. Its songs stay in the queue and in playlists. gofi saves nothing unless the server accepts the change.

Quit gofi first. A Plex server takes --name alone.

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
| `--cookies-from-browser` | string | | Use your YouTube session from BROWSER[:PROFILE] |
| `--forget-google` | bool | | Stop using the Google account for YouTube and delete its sign-in |
| `--google` | bool | | List your YouTube playlists through a Google account |
| `--name` | string | | New name for the source |
| `--no-account` | bool | | Use YouTube without an account |
| `--no-cookies` | bool | | Stop using a browser's YouTube session |
| `--no-google` | bool | | Stop using the Google account for YouTube but keep its sign-in |
| `--password` | bool | | Ask for a new password for a Subsonic or Jellyfin server |
| `--quick-connect` | bool | | Sign in to a Jellyfin server again with Quick Connect |
| `--sign-in` | bool | | Sign in to Google or SoundCloud again |
| `--url` | string | | New address for a Subsonic or Jellyfin server |
| `-u`, `--user` | string | | New account name for a Subsonic or Jellyfin server |
