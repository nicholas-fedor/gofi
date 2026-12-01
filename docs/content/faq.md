---
title: FAQ
description: Short answers to common questions about gofi
weight: 13
---

## Which music sources does gofi play?

Your local music folders, Navidrome and other Subsonic-compatible servers, Jellyfin, Plex, internet radio stations and podcasts. See [Sources](/sources/).

## Does gofi copy my server's library?

No. Only your local folders are indexed. Servers are browsed live, page by page, and gofi keeps what it fetched for up to 10 minutes while it runs. See [Sources](/sources/).

## Where is the configuration file?

There is none. Settings live in gofi's database, and `gofi config` reads and changes them. `gofi config export` writes them as TOML, and `gofi config import` applies such a file, so you can keep them with your dotfiles. See [Settings](/settings/).

## Can I change the key bindings?

No. The keys are fixed. [Keys](/tui/keys/) lists them all.

## Can I use gofi without the TUI?

The commands control a running gofi, but playback runs in the TUI, so start `gofi` in a terminal first, such as in a tmux session or a terminal you keep minimised. The [mini player](/tui/#mini) fits in a small split. See [Remote control](/remote-control/).

## Why can't I add a server while gofi runs?

`gofi source add` and `gofi source remove` handle credentials, which never cross gofi's socket, so they work only while gofi is closed. While it runs, add a Jellyfin, Navidrome or other Subsonic, or Plex server, or YouTube, from the [Sources view](/sources/#adding-sources): `n` opens the add source menu, as **+ Add source** does.

## How do I add a radio station or import a playlist in the TUI?

In the [Radio view](/tui/radio/) (`6`): `n` adds a station by its stream URL, `i` imports an M3U or PLS playlist, and `b` browses radio-browser.info. From the shell, `gofi radio add` and `gofi radio import` do the same, whether gofi runs or not. See [Internet radio](/sources/radio/).

## How do I find a station's stream URL?

Browse radio-browser.info with `b` in the Radio view, or search it with `gofi radio search` and add a station it finds with `gofi radio add --from-browser` and the ID it shows. Each play of a station from the directory tells radio-browser.info that it started. See [Finding stations on radio-browser.info](/sources/radio/#finding-stations-on-radio-browserinfo).

## Does gofi play HLS stations?

Yes, when their segments are MP3, AAC or MPEG-TS. gofi refuses encrypted streams and fragmented MP4 segments. See [HLS stations](/sources/radio/#hls-stations).

## Can I listen to podcasts?

Yes. `gofi podcast add` follows a podcast by its RSS or Atom feed, and `gofi podcast play` plays an episode in the running gofi from where it stopped. `gofi podcast import` and `export` read and write the OPML lists other podcast apps use. The TUI's library views do not list podcasts. See [Podcasts](/sources/podcasts/).

## Does gofi store my passwords?

No. It keeps the least powerful credential each service offers, a token or a key, in your OS keyring or in an encrypted file you choose, and never a password. See [Security and privacy](/security/).

## I have no keyring. Can I still use servers?

Yes. Run `gofi auth init --backend file` to keep credentials in a passphrase-protected file, which gofi asks to unlock once per session. See [Without a keyring](/security/#without-a-keyring).

## Why does my server use plain http?

Because its address starts with `http://`. gofi sends the server's token with each request, so on plain http anyone on the network can read it. gofi warns when you add such an address outside your private network. Use `https://` where you can. Plex is the exception: gofi only ever reaches it over https, or plain http on a private address. See [Plain http](/security/#plain-http).

## Why does Last.fm need my own API key?

gofi signs in to Last.fm with an API account you create, and keeps its key and shared secret in your secrets store. See [Scrobbling](/scrobbling/#lastfm).

## Why does gofi not show cover art?

Covers need the full or compact layout, a terminal of 80×24 or more, and 256 colours or truecolor. See [No cover art](/troubleshooting/#no-cover-art).

## Why are the covers blocky?

Your terminal draws neither kitty graphics nor sixel, or gofi runs where it cannot ask the terminal, such as inside zellij, or inside tmux without passthrough. See [Cover art](/tui/#cover-art).

## Can I play a file without adding it to my library?

Yes, with gofi running: `gofi play song.flac` plays files and folders by path, replacing the queue, and `gofi queue add` adds them to the end.

## Does gofi play gaplessly?

Yes, from every source and in every format, while one track follows another in the queue. See [Gapless playback](/playback/output/#gapless-playback).

## Can two gofis run at once?

One per data directory. A gofi started with another `--data-dir` has its own database, queue and socket. See [Another data directory](/files/#another-data-directory).

## How do I start over?

Close gofi and remove its directories, as [Starting over](/files/#starting-over) shows. To reset only the settings, run `gofi config reset`.

## Where do I report a bug?

On [GitHub](https://github.com/nicholas-fedor/gofi/issues), with the output of `gofi version --verbose` and `gofi doctor`. See [Reporting a bug](/troubleshooting/#reporting-a-bug).
