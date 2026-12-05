---
title: "CLI reference"
description: "Every gofi command and flag, generated from gofi itself"
weight: 50
type: docs
---

gofi is a terminal music player for all your music sources.

These pages are generated from gofi's command tree by `task docs`. `gofi COMMAND --help` prints the same text in the terminal.

## Usage

```text
gofi [flags]
gofi [command]
```

## Commands

| Command | Description |
| --- | --- |
| [gofi auth](/cli-reference/auth/) | Set up and check where credentials are stored |
| [gofi auth init](/cli-reference/auth/init/) | Choose the OS keyring or an encrypted file for credentials |
| [gofi auth status](/cli-reference/auth/status/) | Show where credentials are stored and whether that store works |
| [gofi completion](/cli-reference/completion/) | Generate the autocompletion script for the specified shell |
| [gofi completion bash](/cli-reference/completion/bash/) | Generate the autocompletion script for bash |
| [gofi completion fish](/cli-reference/completion/fish/) | Generate the autocompletion script for fish |
| [gofi completion powershell](/cli-reference/completion/powershell/) | Generate the autocompletion script for powershell |
| [gofi completion zsh](/cli-reference/completion/zsh/) | Generate the autocompletion script for zsh |
| [gofi config](/cli-reference/config/) | Read and change settings |
| [gofi config export](/cli-reference/config/export/) | Write settings as TOML to FILE, or to standard output without one or for - |
| [gofi config get](/cli-reference/config/get/) | Print a setting |
| [gofi config import](/cli-reference/config/import/) | Apply settings from a TOML file |
| [gofi config list](/cli-reference/config/list/) | List every setting |
| [gofi config reset](/cli-reference/config/reset/) | Restore a setting, or every setting, to its default |
| [gofi config set](/cli-reference/config/set/) | Change a setting. Lists take one value per argument |
| [gofi doctor](/cli-reference/doctor/) | Check that gofi can run on this system |
| [gofi favorite](/cli-reference/favorite/) | Mark tracks, albums, artists and stations as favorites |
| [gofi favorite add](/cli-reference/favorite/add/) | Mark the track playing, its album or artist, or a station as a favorite |
| [gofi favorite list](/cli-reference/favorite/list/) | List the favorites, newest first |
| [gofi favorite remove](/cli-reference/favorite/remove/) | Unmark the track playing, its album or artist, or a station |
| [gofi history](/cli-reference/history/) | List what you played recently, newest first |
| [gofi history clear](/cli-reference/history/clear/) | Delete every play from the history |
| [gofi local](/cli-reference/local/) | Scan and search local music |
| [gofi local scan](/cli-reference/local/scan/) | Index the folders in local.paths, or the OS music folder |
| [gofi local search](/cli-reference/local/search/) | Search the local files by title, artist, album and genre |
| [gofi next](/cli-reference/next/) | Skip to the next track |
| [gofi pause](/cli-reference/pause/) | Pause playback |
| [gofi play](/cli-reference/play/) | Play files and folders, or YouTube links, replacing the queue, or resume with neither |
| [gofi playlist](/cli-reference/playlist/) | Create, edit and play your own playlists |
| [gofi playlist add](/cli-reference/playlist/add/) | Add the playing track, or the whole queue, to a playlist |
| [gofi playlist create](/cli-reference/playlist/create/) | Create an empty playlist |
| [gofi playlist delete](/cli-reference/playlist/delete/) | Delete a playlist |
| [gofi playlist list](/cli-reference/playlist/list/) | List the playlists |
| [gofi playlist move](/cli-reference/playlist/move/) | Move an entry of a playlist to another position |
| [gofi playlist play](/cli-reference/playlist/play/) | Play a playlist in the running gofi |
| [gofi playlist remove](/cli-reference/playlist/remove/) | Remove entries from a playlist by their positions |
| [gofi playlist rename](/cli-reference/playlist/rename/) | Rename a playlist |
| [gofi playlist show](/cli-reference/playlist/show/) | List a playlist's entries, with their positions |
| [gofi podcast](/cli-reference/podcast/) | Add, list, refresh, play and remove podcasts |
| [gofi podcast add](/cli-reference/podcast/add/) | Subscribe to a podcast by its feed URL |
| [gofi podcast episodes](/cli-reference/podcast/episodes/) | List a podcast's episodes, newest first |
| [gofi podcast export](/cli-reference/podcast/export/) | Write the podcasts as an OPML subscription list, or to standard output for - |
| [gofi podcast import](/cli-reference/podcast/import/) | Subscribe to every podcast of an OPML subscription list |
| [gofi podcast list](/cli-reference/podcast/list/) | List the podcasts |
| [gofi podcast play](/cli-reference/podcast/play/) | Play an episode in the running gofi, where it stopped |
| [gofi podcast refresh](/cli-reference/podcast/refresh/) | Fetch the feed of a podcast, or of every podcast |
| [gofi podcast remove](/cli-reference/podcast/remove/) | Unsubscribe from a podcast |
| [gofi prev](/cli-reference/prev/) | Restart the track or go back one |
| [gofi queue](/cli-reference/queue/) | List the queue |
| [gofi queue add](/cli-reference/queue/add/) | Add files and folders to the end of the queue |
| [gofi queue clear](/cli-reference/queue/clear/) | Remove every queue entry except the current one |
| [gofi queue jump](/cli-reference/queue/jump/) | Play a queue entry by the ID gofi queue lists |
| [gofi queue move](/cli-reference/queue/move/) | Move a queue entry down by OFFSET places, or up when OFFSET is negative |
| [gofi queue remove](/cli-reference/queue/remove/) | Remove a queue entry by the ID gofi queue lists |
| [gofi queue reshuffle](/cli-reference/queue/reshuffle/) | Shuffle the queue entries up next once |
| [gofi quit](/cli-reference/quit/) | Stop gofi serve, the background service |
| [gofi radio](/cli-reference/radio/) | Add, find, list, import, play and remove internet radio stations |
| [gofi radio add](/cli-reference/radio/add/) | Add a station by its stream URL, or one radio-browser.info lists |
| [gofi radio browse](/cli-reference/radio/browse/) | List the tags, countries or languages of radio-browser.info's stations |
| [gofi radio import](/cli-reference/radio/import/) | Add every station of an M3U or PLS playlist |
| [gofi radio list](/cli-reference/radio/list/) | List the stations |
| [gofi radio play](/cli-reference/radio/play/) | Play a station in the running gofi |
| [gofi radio remove](/cli-reference/radio/remove/) | Remove a station |
| [gofi radio search](/cli-reference/radio/search/) | Find stations in radio-browser.info |
| [gofi repeat](/cli-reference/repeat/) | Set the repeat mode |
| [gofi resume](/cli-reference/resume/) | Resume playback |
| [gofi scrobble](/cli-reference/scrobble/) | Link ListenBrainz and Last.fm, and see what plays wait for them |
| [gofi scrobble lastfm](/cli-reference/scrobble/lastfm/) | Link Last.fm |
| [gofi scrobble lastfm login](/cli-reference/scrobble/lastfm/login/) | Link Last.fm with your own API account from last.fm/api/account/create |
| [gofi scrobble listenbrainz](/cli-reference/scrobble/listenbrainz/) | Link ListenBrainz |
| [gofi scrobble listenbrainz login](/cli-reference/scrobble/listenbrainz/login/) | Link ListenBrainz with the user token from listenbrainz.org/settings |
| [gofi scrobble logout](/cli-reference/scrobble/logout/) | Unlink a service and drop the plays waiting for it |
| [gofi scrobble status](/cli-reference/scrobble/status/) | Show which services are linked and how many plays wait for each |
| [gofi seek](/cli-reference/seek/) | Seek to a position such as 1:30, or by an offset such as +10s |
| [gofi serve](/cli-reference/serve/) | Run gofi in the background without the TUI |
| [gofi shuffle](/cli-reference/shuffle/) | Turn shuffle on or off, or flip it |
| [gofi sleep](/cli-reference/sleep/) | Pause playback after a while or at the end of the track, or show when |
| [gofi source](/cli-reference/source/) | Add, edit, list, test and remove music servers, YouTube and SoundCloud, and choose what search asks |
| [gofi source add](/cli-reference/source/add/) | Add a music server |
| [gofi source add jellyfin](/cli-reference/source/add/jellyfin/) | Add a Jellyfin server, with a password or a Quick Connect code |
| [gofi source add plex](/cli-reference/source/add/plex/) | Add a Plex Media Server, approving gofi on plex.tv |
| [gofi source add soundcloud](/cli-reference/source/add/soundcloud/) | Add your SoundCloud account, through your own SoundCloud app |
| [gofi source add subsonic](/cli-reference/source/add/subsonic/) | Add a Navidrome or other Subsonic-compatible server |
| [gofi source add youtube](/cli-reference/source/add/youtube/) | Turn on YouTube and YouTube Music, played through the yt-dlp you install |
| [gofi source edit](/cli-reference/source/edit/) | Rename a source, or change its address or how it signs in |
| [gofi source list](/cli-reference/source/list/) | List the music servers |
| [gofi source remove](/cli-reference/source/remove/) | Remove a music server, its credentials and its songs in the queue |
| [gofi source search](/cli-reference/source/search/) | Put a music server, or local for the music folders, in search or leave it out |
| [gofi source test](/cli-reference/source/test/) | Log in to a source with its stored credentials |
| [gofi status](/cli-reference/status/) | Show what is playing |
| [gofi stop](/cli-reference/stop/) | Stop playback and keep the queue |
| [gofi theme](/cli-reference/theme/) | Import and export themes |
| [gofi theme export](/cli-reference/theme/export/) | Write a theme as gofi TOML, to PATH or to standard output |
| [gofi theme import](/cli-reference/theme/import/) | Import a gofi, Ghostty, base16 or base24 theme |
| [gofi toggle](/cli-reference/toggle/) | Pause or resume playback |
| [gofi version](/cli-reference/version/) | Print application version |
| [gofi volume](/cli-reference/volume/) | Set the volume in percent, or change it by an offset such as +5 |

## Global flags

These flags work with every command.

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
