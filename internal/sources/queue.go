// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// QueueItems returns the queue items that play an album's tracks, in album order. Each item
// knows where it sits on the album, which the Now playing view shows: its number, how many
// tracks its disc holds, and on an album of several discs its disc, which the album detail
// numbers 2-3 and the item counts from 1 as the detail does. A disc's count is the larger of
// the tracks listed on it and the highest number on it, so a disc whose listing leaves out a
// track the source cannot open never counts fewer tracks than its last number.
//
// Parameters:
//   - tracks: the album's tracks, in disc and track order.
//
// Returns:
//   - []playback.Item: one item per track.
func QueueItems(tracks []media.Track) []playback.Item {
	discs := slices.ContainsFunc(tracks, func(track media.Track) bool { return track.Disc > 1 })
	counts := make(map[int]int)
	listed := make(map[int]int)

	for i := range tracks {
		disc := max(tracks[i].Disc, 1)

		listed[disc]++

		counts[disc] = max(counts[disc], listed[disc], tracks[i].Number)
	}

	items := make([]playback.Item, 0, len(tracks))

	for i := range tracks {
		item, disc := playback.ItemOf(tracks[i]), max(tracks[i].Disc, 1)

		item.Disc, item.TrackCount = 0, counts[disc]
		if discs {
			item.Disc = disc
		}

		items = append(items, item)
	}

	return items
}

// AlbumItems loads an album's tracks as queue items, each knowing where it sits on the album, as
// [QueueItems] makes them.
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

	return QueueItems(tracks), nil
}
