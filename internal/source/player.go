// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

// Player plays the items of one source. The [Registry] holds it under the source's key, and the
// source's [Connection] carries it. Each capability interface is nil when the source lacks it, so
// playback checks the field and never asks the source what it is.
type Player struct {
	// Open opens an item from its start.
	Open Source
	// Seek opens an item partway through, or is nil for a source whose items open from their
	// start only, such as a station.
	Seek Seeker
	// Warm knows which items cannot play, or is nil for a source that never finds out ahead of
	// playing, such as a media server.
	Warm Warmer
	// Report tells the source's server of the plays of its tracks, or is nil for a source whose
	// server hears of none.
	Report Reporter
	// Live reports whether the source's items are live streams, such as a station's. Playback
	// keeps such a stream connected only while it is about to be heard, since what it holds goes
	// stale while nobody listens.
	Live bool
}
