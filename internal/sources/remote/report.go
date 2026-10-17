// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// ReportPlaying shows the song as playing now on the server, through scrobble with
// submission=false.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *subsonicServer) ReportPlaying(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.NowPlaying(ctx, play.Ref), subsonic.ErrNotFound)
}

// ReportPlayed adds one to the song's play count, at the time the play started.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *subsonicServer) ReportPlayed(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.Scrobble(ctx, play.Ref, play.At), subsonic.ErrNotFound)
}

// ReportStopped sends nothing, because a Subsonic server shows a song as playing now only for a
// while after the report.
//
// Returns:
//   - error: always nil.
func (s *subsonicServer) ReportStopped(context.Context, *sources.Play) error {
	return nil
}

// ReportPlaying shows the item as playing now on the server, through a progress report at the
// start. A start report would count a play at once, so none is sent.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *jellyfinServer) ReportPlaying(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.ReportProgress(ctx, play.Ref, play.Position), jellyfin.ErrNotFound)
}

// ReportPlayed marks the item played for the user, at the time the play started, which adds
// one to its play count.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *jellyfinServer) ReportPlayed(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.MarkPlayed(ctx, s.userID, play.Ref, play.At), jellyfin.ErrNotFound)
}

// ReportStopped clears the item from playing now on the server, with where it stopped, which
// counts no play.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *jellyfinServer) ReportStopped(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.ReportStopped(ctx, play.Ref, play.Position), jellyfin.ErrNotFound)
}

// unknownTrack marks a server's not found as [sources.ErrUnknownTrack], and returns any other error as
// it is.
//
// Parameters:
//   - err: the call failure, or nil.
//   - notFound: the not found error of the server's kind.
//
// Returns:
//   - error: err, wrapped with [sources.ErrUnknownTrack] when it matches notFound.
func unknownTrack(err, notFound error) error {
	if errors.Is(err, notFound) {
		return fmt.Errorf("%w: %w", sources.ErrUnknownTrack, err)
	}

	return err
}
