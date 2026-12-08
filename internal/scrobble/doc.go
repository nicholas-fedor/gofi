// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scrobble declares how gofi reports plays to ListenBrainz, to Last.fm, and to the music
// server each track comes from, and keeps the links to the user's accounts.
//
// Each scrobbling service the user links, such as ListenBrainz or Last.fm, is a [Service]. It
// declares its names, its setting, its credentials and the plays it takes, and opens the
// [Sender] that reports to it. ListenBrainz takes any play with an artist and a title, a radio
// stream's title among them. Last.fm counts a track by its length. A stream title gives no
// length, so Last.fm never hears of radio. The music servers are no such service: each hears of
// its own tracks' plays through the reporter of the source gofi connected.
//
// [Link] stores a sign-in's credentials and records the link, and [Unlink] removes them with the
// plays that wait for the service. The queue stores what each service needs to record a play,
// never a credential.
//
// A [Report] is what the scrobbler says of the services. It says:
//   - whether each scrobbling service is linked and on, and whether it refused the sign-in.
//   - how the current play stands with each: playing, counted, sent, queued after a failure, or
//     refused.
//   - how many plays wait for each.
package scrobble
