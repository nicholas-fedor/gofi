---
title: Now Playing
description: The Now playing view with the cover, the track's details, the scrobble row and what is up next
weight: 6
---

`o` opens the Now playing view over the main panel, and `o` or `esc` closes it. `.` closes it too, and shows the playing track in its album or the queue. A click on the player's cover or title opens and closes it too.

It shows the cover large, the title, the artist, and a line with the album, the year and the track number, such as `track 6 of 11`, or `disc 2 · track 3 of 9` on an album of several discs. Below them, as far as gofi knows them:

| Row        | Shows                                                                                                                                                                   |
|------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Format     | The file's codec and quality                                                                                                                                            |
| ReplayGain | The gain gofi applies and where it comes from, such as `album  −7.1 dB  (peak 0.98)`, with `· limited` when the clip limit lowered it. Left out while ReplayGain is off |
| Source     | The source, and the server's host, such as `Navidrome · music.home.lan`                                                                                                 |
| Output     | The audio output, its sample rate and sample format                                                                                                                     |
| Scrobble   | A mark for Last.fm and for ListenBrainz, when each is linked and on                                                                                                     |

The [Scrobble row](/scrobbling/#the-scrobble-row) marks whether the play has counted yet, and whether it was sent, queued or refused.

**UP NEXT** lists up to 6 of the tracks that follow. With nothing playing, the view reads `Nothing playing` and `Pick something from your library`.

## Links

A click on these goes where they point, and closes the view:

| Click on         | Opens                                                                   |
|------------------|-------------------------------------------------------------------------|
| The artist       | The artist's albums on the track's source, where gofi lists that source |
| The album line   | The album on the track's source at the track, where gofi lists it       |
| The Source row   | The Sources view, with that source's card in focus                      |
| The Scrobble row | Settings, at Scrobbling                                                 |
| **UP NEXT**      | The Queue view                                                          |

A double-click on an UP NEXT entry plays it. The player's artist and album lines link the same way.

While a station plays, the title is the song the station names, the artist line is the station, and Source reads `Internet radio`. While a [podcast](/sources/podcasts/#podcasts-in-the-tui) episode plays, the artist is the podcast's author, the album is the podcast, and Source reads `Podcast`.

The playback keys keep working while the view is open. `*` marks what plays as a [favorite](/playback/favorites/), or unmarks it, a station as the station, and the player marks a favorite with a `*` after its title, or a station's after its name. `P` opens the [Add to playlist](/tui/library/#add-to-playlist) menu for the track that plays. `1` to `7`, `/`, `,`, `ctrl+s` and `ctrl+o` close the view and then do what they do.
