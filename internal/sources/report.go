// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"time"
)

// Reporter tells a server what its user plays, so the server's play counts and what it shows
// as playing now follow gofi. Each kind of server hears what it understands, and leaves the
// rest out.
type Reporter interface {
	// ReportPlaying tells the server that the track started playing, without counting a play.
	ReportPlaying(ctx context.Context, play *Play) error
	// ReportPlayed tells the server that the play counts, which adds one to its play count.
	ReportPlayed(ctx context.Context, play *Play) error
	// ReportStopped tells the server that the track stopped playing, without counting a play.
	ReportStopped(ctx context.Context, play *Play) error
}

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
