// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"time"
)

// Play is one play of a server's own track, as the server hears of it.
type Play struct {
	// At is when the play started.
	At time.Time
	// Ref is the track's Ref.
	Ref string
	// Title is the track's title, which a server that cannot look a track up by its Ref finds it
	// by.
	Title string
	// Position is how far the track played, for a stop report.
	Position time.Duration
	// Length is the track's length, or 0 when unknown.
	Length time.Duration
}

// ErrUnknownTrack is returned by a server's play report when the server does not have the
// track the report names, so no report for it can succeed.
var ErrUnknownTrack = errors.New("the server does not have the track")
