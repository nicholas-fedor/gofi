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
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// Art returns an album's or a playlist's primary image, scaled to at most [source.ArtSize]
// pixels a side. The token goes in the Authorization header only.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album's or the playlist's item ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [source.ErrNoArt] for an item without a primary image, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return cover(s.client.PrimaryImage(ctx, album, source.ArtSize))
}

// ReportPlaying shows the item as playing now on the server, through a progress report at the
// start. A start report would count a play at once, so none is sent.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlaying(ctx context.Context, play *source.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return source.UnknownTrack(s.client.ReportProgress(ctx, play.Ref, play.Position), api.ErrNotFound)
}

// ReportPlayed marks the item played for the user at the time the play started. That adds one
// to its play count.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlayed(ctx context.Context, play *source.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return source.UnknownTrack(s.client.MarkPlayed(ctx, s.userID, play.Ref, play.At), api.ErrNotFound)
}

// ReportStopped clears the item from playing now on the server and sends where it stopped. That
// counts no play.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the item ID.
//
// Returns:
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) ReportStopped(ctx context.Context, play *source.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return source.UnknownTrack(s.client.ReportStopped(ctx, play.Ref, play.Position), api.ErrNotFound)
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
//   - error: err, also matching [source.ErrNoArt] when the server has no image or sent an empty one.
func cover(img httpx.Image, err error) (io.ReadCloser, string, error) {
	switch {
	case err == nil:
		return io.NopCloser(bytes.NewReader(img.Data)), img.Type, nil
	case errors.Is(err, api.ErrNotFound) || errors.Is(err, httpx.ErrEmptyImage):
		return nil, "", fmt.Errorf("%w: %w", source.ErrNoArt, err)
	default:
		return nil, "", err
	}
}
