// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Art returns an album's or a playlist's cover image through getCoverArt, scaled to
// [sources.ArtSize] pixels a side: an album's by its ID, and a playlist's by the cover art ID
// the playlist listing gave it, or by its ID before a listing. The signature goes in the
// request's query only, and failures carry the redacted URL.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - album: the album ID or the playlist ID.
//
// Returns:
//   - [io.ReadCloser]: the image, read whole.
//   - string: the media type the server sent.
//   - error: [sources.ErrNoArt] for an album or a playlist without a cover, or the call failure.
func (s *server) Art(ctx context.Context, album string) (io.ReadCloser, string, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return cover(s.client.CoverArt(ctx, s.coverID(album), sources.ArtSize))
}

// ReportPlaying shows the song as playing now on the server, through scrobble with
// submission=false.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlaying(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.NowPlaying(ctx, play.Ref))
}

// ReportPlayed adds one to the song's play count, at the time the play started.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - play: the play, whose Ref is the song ID.
//
// Returns:
//   - error: [sources.ErrUnknownTrack], or the call failure.
func (s *server) ReportPlayed(ctx context.Context, play *sources.Play) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return unknownTrack(s.client.Scrobble(ctx, play.Ref, play.At))
}

// ReportStopped sends nothing, because a Subsonic server shows a song as playing now only for a
// while after the report.
//
// Returns:
//   - error: always nil.
func (s *server) ReportStopped(context.Context, *sources.Play) error {
	return nil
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

// unknownTrack marks a play report the server refused because it does not have the song, so the
// report is not tried again.
//
// Parameters:
//   - err: the report's failure, or nil.
//
// Returns:
//   - error: err, wrapped with [sources.ErrUnknownTrack] when the server has no such song.
func unknownTrack(err error) error {
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: %w", sources.ErrUnknownTrack, err)
	}

	return err
}
