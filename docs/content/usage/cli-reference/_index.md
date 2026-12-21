---
title: "CLI Reference"
description: "Every gofi command and flag"
weight: 50
type: docs
---

`gofi COMMAND --help` prints the same help in the terminal.

## Usage

```text
gofi [flags]
gofi [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi auth](auth/) | Set up and check where credentials are stored |
| [gofi auth init](auth/init/) | Choose the OS keyring or an encrypted file for credentials |
| [gofi auth status](auth/status/) | Show where credentials are stored and whether that store works |
| [gofi completion](completion/) | Generate the autocompletion script for the specified shell |
| [gofi completion bash](completion/bash/) | Generate the autocompletion script for bash |
| [gofi completion fish](completion/fish/) | Generate the autocompletion script for fish |
| [gofi completion powershell](completion/powershell/) | Generate the autocompletion script for powershell |
| [gofi completion zsh](completion/zsh/) | Generate the autocompletion script for zsh |
| [gofi config](config/) | Read and change settings |
| [gofi config export](config/export/) | Export the settings as TOML |
| [gofi config get](config/get/) | Print a setting |
| [gofi config import](config/import/) | Apply settings from a TOML file |
| [gofi config list](config/list/) | List every setting |
| [gofi config reset](config/reset/) | Restore one setting or all settings to their defaults |
| [gofi config set](config/set/) | Change a setting |
| [gofi doctor](doctor/) | Check that gofi can run on this system |
| [gofi favorite](favorite/) | Mark tracks, albums, artists, and stations as favorites |
| [gofi favorite add](favorite/add/) | Add a favorite |
| [gofi favorite list](favorite/list/) | List your favorites |
| [gofi favorite remove](favorite/remove/) | Remove a favorite |
| [gofi history](history/) | List what you played recently |
| [gofi history clear](history/clear/) | Delete every play from the history |
| [gofi local](local/) | Scan and search local music |
| [gofi local scan](local/scan/) | Index your music folders |
| [gofi local search](local/search/) | Search the local files by title, artist, album, and genre |
| [gofi next](next/) | Skip to the next track |
| [gofi pause](pause/) | Pause playback |
| [gofi play](play/) | Play files, folders, or YouTube links |
| [gofi playlist](playlist/) | Create, edit, and play your own playlists |
| [gofi playlist add](playlist/add/) | Add the current track or the whole queue to a playlist |
| [gofi playlist create](playlist/create/) | Create an empty playlist |
| [gofi playlist delete](playlist/delete/) | Delete a playlist |
| [gofi playlist list](playlist/list/) | List the playlists |
| [gofi playlist move](playlist/move/) | Move an entry of a playlist to another position |
| [gofi playlist play](playlist/play/) | Play a playlist in the running gofi |
| [gofi playlist remove](playlist/remove/) | Remove entries from a playlist by their positions |
| [gofi playlist rename](playlist/rename/) | Rename a playlist |
| [gofi playlist show](playlist/show/) | List a playlist's entries with their positions |
| [gofi podcast](podcast/) | Add, list, refresh, play, and remove podcasts |
| [gofi podcast add](podcast/add/) | Subscribe to a podcast by its feed URL |
| [gofi podcast episodes](podcast/episodes/) | List a podcast's episodes |
| [gofi podcast export](podcast/export/) | Export the podcasts to an OPML subscription list |
| [gofi podcast import](podcast/import/) | Subscribe to every podcast of an OPML subscription list |
| [gofi podcast list](podcast/list/) | List the podcasts |
| [gofi podcast play](podcast/play/) | Play an episode in the running gofi |
| [gofi podcast refresh](podcast/refresh/) | Fetch the feed of one podcast or of all |
| [gofi podcast remove](podcast/remove/) | Unsubscribe from a podcast |
| [gofi prev](prev/) | Restart the track or go back one |
| [gofi queue](queue/) | List the queue |
| [gofi queue add](queue/add/) | Add files and folders to the end of the queue |
| [gofi queue clear](queue/clear/) | Remove every queue entry except the current one |
| [gofi queue jump](queue/jump/) | Play a queue entry by the ID gofi queue lists |
| [gofi queue move](queue/move/) | Move a queue entry by OFFSET places |
| [gofi queue remove](queue/remove/) | Remove a queue entry by the ID gofi queue lists |
| [gofi queue reshuffle](queue/reshuffle/) | Shuffle the queue entries up next once |
| [gofi quit](quit/) | Stop the background service |
| [gofi radio](radio/) | Add, find, list, import, play, and remove internet radio stations |
| [gofi radio add](radio/add/) | Add a station by its stream URL or from radio-browser.info |
| [gofi radio browse](radio/browse/) | List the tags, countries, or languages of radio-browser.info's stations |
| [gofi radio import](radio/import/) | Add every station of an M3U or PLS playlist |
| [gofi radio list](radio/list/) | List the stations |
| [gofi radio play](radio/play/) | Play a station in the running gofi |
| [gofi radio remove](radio/remove/) | Remove a station |
| [gofi radio search](radio/search/) | Find stations in radio-browser.info |
| [gofi repeat](repeat/) | Set the repeat mode |
| [gofi resume](resume/) | Resume playback |
| [gofi scrobble](scrobble/) | Manage scrobbling to ListenBrainz and Last.fm |
| [gofi scrobble lastfm](scrobble/lastfm/) | Link Last.fm |
| [gofi scrobble lastfm login](scrobble/lastfm/login/) | Link Last.fm with your own API account from last.fm/api/account/create |
| [gofi scrobble listenbrainz](scrobble/listenbrainz/) | Link ListenBrainz |
| [gofi scrobble listenbrainz login](scrobble/listenbrainz/login/) | Link ListenBrainz with the user token from listenbrainz.org/settings |
| [gofi scrobble logout](scrobble/logout/) | Unlink a service and drop the plays waiting for it |
| [gofi scrobble status](scrobble/status/) | Show which services are linked and how many plays wait for each |
| [gofi seek](seek/) | Seek to a position or by an offset |
| [gofi serve](serve/) | Run gofi in the background without the TUI |
| [gofi shuffle](shuffle/) | Turn shuffle on or off |
| [gofi sleep](sleep/) | Set or show the sleep timer |
| [gofi source](source/) | Manage music servers, YouTube, and SoundCloud |
| [gofi source add](source/add/) | Add a music server, YouTube, or SoundCloud |
| [gofi source add jellyfin](source/add/jellyfin/) | Add a Jellyfin server with a password or a Quick Connect code |
| [gofi source add plex](source/add/plex/) | Add a Plex Media Server |
| [gofi source add soundcloud](source/add/soundcloud/) | Add your SoundCloud account |
| [gofi source add subsonic](source/add/subsonic/) | Add a Navidrome or other Subsonic-compatible server |
| [gofi source add youtube](source/add/youtube/) | Add YouTube and YouTube Music |
| [gofi source edit](source/edit/) | Rename a source or change its address or sign-in |
| [gofi source list](source/list/) | List the sources you added |
| [gofi source remove](source/remove/) | Remove a source, its credentials, and its songs in the queue |
| [gofi source search](source/search/) | Include or exclude a source from search |
| [gofi source test](source/test/) | Sign in to a source with its stored credentials |
| [gofi status](status/) | Show what is playing |
| [gofi stop](stop/) | Stop playback and keep the queue |
| [gofi theme](theme/) | Import and export themes |
| [gofi theme export](theme/export/) | Export a theme as TOML |
| [gofi theme import](theme/import/) | Import a gofi, Ghostty, base16, or base24 theme |
| [gofi toggle](toggle/) | Pause or resume playback |
| [gofi version](version/) | Print gofi's version |
| [gofi volume](volume/) | Set the volume or change it by an offset |

## Global Flags

These flags work with every command.

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level (--log-level takes priority) |
| `--log-level` | string | `info` | Log level: debug, info, warn, or error (env GOFI_LOG_LEVEL) |
