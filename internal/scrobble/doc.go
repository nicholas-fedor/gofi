// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scrobble reports plays to ListenBrainz, to Last.fm, and to the music server each
// track comes from.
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
// A live radio stream counts by the title the station says is on air. It counts only on
// ListenBrainz, which takes any artist and title. A title of the form Artist - Title counts when
// the station replaces it after 30 seconds of it were heard, or after 4 minutes. Last.fm counts a
// track by its length. A stream title gives no length, so Last.fm never hears of radio. A podcast
// episode is no music play, so no service hears of it.
//
// Each scrobbling service the user links, such as ListenBrainz or Last.fm, is a [Service]. It
// declares its names, its setting, its credentials and the plays it takes, and opens the
// [Sender] that reports to it. The music servers are no such service: each hears of its own
// tracks' plays through the reporter of the source gofi connected.
//
// A dispatcher goroutine does the I/O. When a play starts, each service hears of it as playing
// now. When it counts, it waits in the database's scrobble queue for each service that takes it.
// Then it goes out at once, in batches of up to 50. A submission that fails waits and tries
// again. The wait is a minute at first and doubles each time, up to an hour. The play keeps
// waiting until it goes out or is 14 days old, the oldest play Last.fm takes. A play a service
// refuses for good is dropped and logged once. The queue holds what each service needs to record
// the play, never a credential.
//
// The dispatcher hands [Deps.Report] a [Report] when it starts and when plays start and count. It
// hands one after each submission too. A report says:
//   - whether each scrobbling service is linked and on, and whether it refused the sign-in.
//   - how the current play stands with each: playing, counted, sent, queued after a failure, or
//     refused.
//   - how many plays wait for each.
//
// The running gofi passes the reports to the TUI, which shows them without counting plays itself.
//
// The settings scrobble.listenbrainz, scrobble.lastfm and scrobble.servers turn each kind of
// service on and off, and are read before each submission. A service that is not linked, or
// whose credentials are missing, is skipped quietly. A service that refused the sign-in hears
// nothing more until the user links it again, and its plays wait for that.
package scrobble
