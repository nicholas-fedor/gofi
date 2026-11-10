// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

// PlayState is how the current play stands with one service.
type PlayState int

// Report is what the scrobbler says of ListenBrainz and Last.fm, for the TUI to show. It says
// whether each is linked and on and how the current play stands with it. It counts the plays that
// wait for each. It holds no account name and no credential.
type Report struct {
	// Stream is the stream title the current play is for, or "" for a track.
	Stream string
	// Services holds ListenBrainz, then Last.fm.
	Services []ServiceReport
	// Entry is the ID of the queue entry of the current play, or 0 before any play.
	Entry uint64
}

// ServiceReport is how one service stands.
type ServiceReport struct {
	// Service names the service: [ListenBrainz] or [Lastfm].
	Service string
	// Queued counts the plays waiting for the service.
	Queued int
	// Play is how the current play stands with the service.
	Play PlayState
	// Linked reports whether the service is linked.
	Linked bool
	// On reports whether the service's setting is on.
	On bool
	// Failing reports whether the service's calls have failed since it last took a submission.
	Failing bool
	// Refused reports whether the service refused the sign-in, so it waits for the user to sign
	// in again.
	Refused bool
}

// How a play stands with a service.
const (
	// PlayNone is no play, or a play the service does not take.
	PlayNone PlayState = iota
	// PlayPlaying is a play that has not counted yet.
	PlayPlaying
	// PlayCounted is a play that counted and goes out now.
	PlayCounted
	// PlaySent is a play the service recorded.
	PlaySent
	// PlayQueued is a play whose submission failed, which waits to go later.
	PlayQueued
	// PlayRefused is a play the service refused for good.
	PlayRefused
)
