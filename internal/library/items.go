// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// OwnItems gives the queue items of one of gofi's own playlists, as [playlists.Library.Items]
// does.
type OwnItems interface {
	// Items returns the items of the playlist's entries that can play, in playlist order, each
	// under its own source, with how many were left out.
	Items(ctx context.Context, id int64) ([]playback.Item, int, error)
}

// PlaylistItems loads the queue items that play a playlist: the entries of one of gofi's own
// playlists that can play, as own gives them, each under its own source, or another source's
// tracks as [playback.ListQueue] queues them, without the ones its source found cannot play.
//
// Parameters:
//   - ctx: bounds the requests.
//   - lister: the playlist's source.
//   - warm: knows which of the source's tracks cannot play, or is nil.
//   - own: gofi's own playlists when the playlist is one of them, or nil.
//   - from: the playlist, as its source's key and its ref.
//
// Returns:
//   - []playback.Item: the items, in playlist order.
//   - error: the failure to load them, such as [ErrBadRef] for a ref no playlist of gofi's own
//     has.
func PlaylistItems(
	ctx context.Context, lister source.PlaylistBrowser, warm source.Warmer, own OwnItems, from media.Origin,
) ([]playback.Item, error) {
	if own != nil && !BuiltIn(from.Ref) {
		id, err := ParseRef(from.Ref)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		items, _, err := own.Items(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("load playlist: %w", err)
		}

		return items, nil
	}

	tracks, err := lister.PlaylistTracks(ctx, from.Ref)
	if err != nil {
		return nil, fmt.Errorf("load playlist: %w", err)
	}

	if warm != nil {
		tracks = slices.DeleteFunc(tracks, func(track media.Track) bool { return warm.Unavailable(track.Ref) })
	}

	return playback.ListQueue(tracks, from), nil
}
