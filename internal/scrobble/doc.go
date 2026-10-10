// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scrobble reports plays to ListenBrainz, to Last.fm, and to the music server each
// track comes from.
//
// It is a subscriber of the playback controller. A watch goroutine turns snapshots into plays
// without any I/O: the time a play counts as played is the sum of its position's moves while
// it plays, on the same queue entry, so a pause adds nothing and a seek, a move the time between
// two snapshots does not explain, adds nothing either. A play counts once it has played 30
// seconds and half of the track or 4 minutes, whichever comes first, as the Last.fm and
// ListenBrainz guidelines ask. A track under 30 seconds never counts, and one of unknown length
// counts after 4 minutes. A jump back to the start of a track that already counted, as repeat
// one and going back to the start do, begins a new play.
//
// A live radio stream counts by the title the station says is on air, and only on ListenBrainz,
// which takes any artist and title: a title of the form Artist - Title counts when the station
// replaces it after 30 seconds of it were heard, or after 4 minutes. Last.fm counts a track by
// its length, which a stream title does not give, so it never hears of radio. A podcast episode
// is no music play, so no service hears of it.
//
// A dispatcher goroutine does the I/O. When a play starts, each service hears of it as playing
// now. When it counts, it waits in the database's scrobble queue for each service that takes it,
// then goes out at once, in batches of up to 50. A submission that fails waits and tries again
// after a minute, then two, four and so on up to an hour, until it goes out or is 14 days old,
// the oldest play Last.fm takes. A play a service refuses for good is dropped and logged once.
// The queue holds what each service needs to record the play, never a credential.
//
// The dispatcher hands a [Feed] a [Report] as it starts, as plays start and count, and after
// each submission: whether ListenBrainz and Last.fm are linked and on, how the current play
// stands with each, from playing to counted, then sent, queued after a failure or refused, and
// how many plays wait for each. The feed holds the latest report only, so publishing never
// waits for its reader, and the TUI shows the reports without counting plays itself.
//
// The settings scrobble.listenbrainz, scrobble.lastfm and scrobble.servers turn each kind of
// service on and off, and are read before each submission. A service that is not linked, or
// whose credentials are missing, is skipped quietly.
package scrobble
