// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Art returns an album's or a playlist's primary image, scaled to at most [sources.ArtSize]
// pixels a side. The token goes in the Authorization header only.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's or the playlist's item ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an item without a primary image, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return cover(s.client.PrimaryImage(ctx, album, sources.ArtSize))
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
func (s *server) ReportPlaying(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.ReportProgress(ctx, play.Ref, play.Position))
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
func (s *server) ReportPlayed(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.MarkPlayed(ctx, s.userID, play.Ref, play.At))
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
func (s *server) ReportStopped(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.ReportStopped(ctx, play.Ref, play.Position))
}

// cover turns a cover art download into the cover a source returns, telling an album without
// one apart from a failure.
//
// Parameters:
//   - img: the download.
//   - err: the download's failure, or nil.
//
// Returns:
//   - [io.ReadCloser]: the image, or nil on failure.
//   - string: the media type the server sent.
//   - error: err, also matching [sources.ErrNoArt] when the server has no image or sent an empty one.
func cover(img httpx.Image, err error) (io.ReadCloser, string, error) {
	switch {
	case err == nil:
		return io.NopCloser(bytes.NewReader(img.Data)), img.Type, nil
	case errors.Is(err, ErrNotFound) || errors.Is(err, httpx.ErrEmptyImage):
		return nil, "", fmt.Errorf("%w: %w", sources.ErrNoArt, err)
	default:
		return nil, "", err
	}
}

// unknownTrack marks a play report the server refused because it does not have the item, so the
// report is not tried again.
//
// Parameters:
//   - err: the report's failure, or nil.
//
// Returns:
//   - error: err, wrapped with [sources.ErrUnknownTrack] when the server has no such item.
func unknownTrack(err error) error {
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: %w", sources.ErrUnknownTrack, err)
	}

	return err
}
