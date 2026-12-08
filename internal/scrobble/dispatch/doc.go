// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package dispatch runs the scrobbler, which reports plays to the scrobbling services the user
// linked and to the music server each track comes from.
//
// It is a subscriber of the playback controller. A watch goroutine turns snapshots into plays
// without any I/O. The time a play counts as played is the sum of its position's moves while it
// plays on the same queue entry. A pause adds nothing. A seek, which is a move that the time
// between two snapshots does not explain, adds nothing either. As the Last.fm and ListenBrainz
// guidelines ask, a play counts once it has played 30 seconds and either half of the track or 4
// minutes, whichever comes first. A track under 30 seconds never counts, and one of unknown
// length counts after 4 minutes. Repeat one and going back to the start jump back to the start
// of a track. When that track already counted, the jump begins a new play.
//
// A live radio stream counts by the title the station says is on air. A title of the form
// Artist - Title counts when the station replaces it after 30 seconds of it were heard, or after
// 4 minutes. Each service says whether it takes such a play. A podcast episode is no music play,
// so no service hears of it.
//
// A dispatcher goroutine does the I/O. When a play starts, each service hears of it as playing
// now. When it counts, it waits in the scrobble queue for the services that take it. Then it
// goes out at once, in batches. A submission that fails waits and tries again, as the queue puts
// it off. A play that a service refuses permanently is dropped and logged once.
//
// The dispatcher hands [Deps.Report] a report when it starts and when plays start and count. It
// hands one after each submission too. The running gofi passes the reports to the TUI, which
// shows them without counting plays itself.
//
// The settings scrobble.listenbrainz, scrobble.lastfm and scrobble.servers turn each kind of
// service on and off, and are read before each submission. A service that is not linked, or
// whose credentials are missing, is skipped without a log entry. A service that refused the
// sign-in hears nothing more until the user links it again, and its plays wait for that.
package dispatch
