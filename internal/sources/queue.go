// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// AlbumItems loads an album's tracks as queue items, each knowing where it sits on the album, as
// [playback.QueueOf] makes them.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the album's source.
//   - album: the Ref of the album.
//
// Returns:
//   - []playback.Item: the album's tracks in order.
//   - error: the failure to list the tracks.
func AlbumItems(ctx context.Context, browser Browser, album string) ([]playback.Item, error) {
	tracks, err := browser.AlbumTracks(ctx, album)
	if err != nil {
		return nil, fmt.Errorf("load album: %w", err)
	}

	return playback.QueueOf(tracks), nil
}
