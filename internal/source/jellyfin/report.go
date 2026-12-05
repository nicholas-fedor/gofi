// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/catalog"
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

	img, err := s.client.PrimaryImage(ctx, album, source.ArtSize)

	return source.Cover(img, err, api.ErrNotFound)
}

// PlayCount returns the user's play count and last play of the item, as the server keeps them in
// the user's data of the item.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - track: the track, whose Ref is the item ID.
//
// Returns:
//   - catalog.PlayCount: the server's count.
//   - error: [source.ErrUnknownTrack], or the call failure.
func (s *server) PlayCount(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	data, err := s.client.UserData(ctx, s.userID, track.Ref)
	if err != nil {
		return catalog.PlayCount{}, source.UnknownTrack(err, api.ErrNotFound)
	}

	return catalog.PlayCount{Last: data.LastPlayed(), Count: data.PlayCount}, nil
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
