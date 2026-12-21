---
title: FAQ
description: Short answers to common questions about gofi
weight: 4
---

## Which Music Sources Does gofi Play?

These sources:

- Your local music folders.
- Navidrome and other Subsonic-compatible servers, Jellyfin and Plex.
- YouTube and YouTube Music, through the yt-dlp you install.
- SoundCloud, through an app you register with SoundCloud.
- Internet radio stations and podcasts.

See [Sources](../../sources/).

## Does gofi Copy My Server's Library?

It copies the lists, never the music. gofi keeps each server's album and track lists in its database, so they scroll as fast as your local files. It asks the server whether its library changed as it starts and every 15 minutes. Your music stays on the server and streams as you play it. YouTube and SoundCloud are browsed live, page by page. See [Sources](../../sources/).

## Where Is the Configuration File?

gofi has none. Settings are kept in gofi's database, and `gofi config` reads and changes them. `gofi config export` writes them as TOML, and `gofi config import` applies such a file, so you can keep them with your dotfiles. See [Settings](../../usage/settings/).

## Can I Change the Key Bindings?

No. The keys are fixed. [Keys](../../usage/tui/keys/) lists them all.

## Can I Use gofi Without the TUI?

Yes. `gofi serve` runs gofi in the background without the TUI, and the [remote control commands](../../usage/remote-control/) control it. On Linux with systemd, its systemd user service can start it when you log in. On Linux and macOS, `gofi` in any terminal opens the TUI on it, and `q` closes that TUI while the music plays on. See [Background service](../../usage/desktop/#background-service).

## Why Can't I Add a Server While gofi Runs?

`gofi source add`, `gofi source edit` and `gofi source remove` handle credentials, which never cross gofi's socket, so they work only while gofi is closed. While it runs, add a server, YouTube or SoundCloud from the [Sources view](../../sources/#adding-sources). `n` opens the add source menu, as **+ Add source** does.

## How Do I Add a Radio Station or Import a Playlist in the TUI?

In the [Radio view](../../usage/tui/radio/) (`6`): `n` adds a station by its stream URL, `i` imports an M3U or PLS playlist, and `b` browses radio-browser.info. From the shell, `gofi radio add` and `gofi radio import` do the same, whether gofi runs or not. See [Internet radio](../../sources/radio/).

## How Do I Find a Station's Stream URL?

Browse radio-browser.info with `b` in the Radio view, or search it with `gofi radio search` and add a station it finds with `gofi radio add --from-browser` and the ID it shows. Each play of a station from the directory tells radio-browser.info that it started. See [Finding stations on radio-browser.info](../../sources/radio/#finding-stations-on-radio-browserinfo).

## Does gofi Play HLS Stations?

Yes, when their segments are MP3, AAC or MPEG-TS. gofi refuses encrypted streams and fragmented MP4 segments. See [HLS stations](../../sources/radio/#hls-stations).

## Can I Listen to Podcasts?

Yes. `gofi podcast add` follows a podcast by its RSS or Atom feed, and `gofi podcast play` plays an episode in the running gofi from where it stopped. `gofi podcast import` and `export` read and write the OPML lists other podcast apps use. The TUI's library views do not list podcasts. See [Podcasts](../../sources/podcasts/).

## Does gofi Store My Passwords?

No. It keeps the least powerful credential each service offers, a token or a key, in your OS keyring or in an encrypted file you choose, and never a password. See [Security and privacy](../security/).

## I Have No Keyring. Can I Still Use Servers?

Yes. Run `gofi auth init --backend file` to keep credentials in a passphrase-protected file, which gofi asks to unlock once per session. See [Without a keyring](../security/#without-a-keyring).

## Why Does My Server Use Plain HTTP?

Because its address starts with `http://`. gofi sends the server's token with each request, so on plain http anyone on the network can read it. gofi warns when you add such an address outside your private network. Use `https://` where you can. Plex is the exception: gofi only ever connects to it over https, or plain http on a private address. See [Plain http](../security/#plain-http).

## Why Does Last.fm Need My Own API Key?

gofi signs in to Last.fm with an API account you create, and keeps its key and shared secret in your secrets store. See [Scrobbling](../../usage/scrobbling/#lastfm).

## Why Does gofi Not Show Cover Art?

Covers need the full or compact layout, a terminal of 80×24 or more, and 256 colours or truecolor. See [No cover art](../troubleshooting/#no-cover-art).

## Why Are the Covers Blocky?

Your terminal draws neither kitty graphics nor sixel, or gofi runs where it cannot ask the terminal, such as inside zellij, or inside tmux without passthrough. See [Cover art](../../usage/tui/#cover-art).

## Can I Play a File Without Adding It to My Library?

Yes, with gofi running: `gofi play song.flac` plays files and folders by path, replacing the queue, and `gofi queue add` adds them to the end.

## Does gofi Play Gaplessly?

Yes, from every source and in every format, while one track follows another in the queue. See [Gapless playback](../../usage/playback/output/#gapless-playback).

## Can More Than One gofi Run at Once?

One per data directory. A gofi started with another `--data-dir` has its own database, queue and socket. See [Another data directory](../files/#another-data-directory).

## How Do I Start Over?

Close gofi and remove its directories, as [Starting over](../files/#starting-over) shows. To reset only the settings, run `gofi config reset`.

## Where Do I Report a Bug?

On [GitHub](https://github.com/nicholas-fedor/gofi/issues), with the output of `gofi version --verbose` and `gofi doctor`. See [Reporting a bug](../troubleshooting/#reporting-a-bug).
