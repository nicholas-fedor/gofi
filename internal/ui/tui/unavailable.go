// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// goneFunc reports whether a track's source found it cannot play, as [sources.Warmer]'s
// Unavailable does, such as a removed or private YouTube video.
type goneFunc func(key, ref string) bool

// unavailableCopy reads in place of the Channel column of a YouTube playlist's row, and of the
// length of a YouTube search's video, that cannot play. No board shows it.
const unavailableCopy = "unavailable"

// warmer returns the source with key when it warms its items and knows which cannot play.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - sources.Warmer: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The source is found by the optional interface it implements.
func (m *Model) warmer(key string) (sources.Warmer, bool) {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil, false
	}

	for _, part := range []any{src.Searcher, src.Lists} {
		if warmer, is := part.(sources.Warmer); is {
			return warmer, true
		}
	}

	return nil, false
}

// unavailable reports whether a track's source found it cannot play. It asks the source, which
// sends no request.
//
// Parameters:
//   - key: the track's source.
//   - ref: the track.
//
// Returns:
//   - bool: whether the track is known to be unavailable.
func (m *Model) unavailable(key, ref string) bool {
	warmer, ok := m.warmer(key)

	return ok && warmer.Unavailable(ref)
}

// isGone reports whether a track is known to be unavailable, through gone when there is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - bool: whether it is unavailable.
func isGone(gone goneFunc, track *sources.Track) bool {
	return gone != nil && gone(track.Source, track.Ref)
}

// availableQueue leaves the tracks known to be unavailable out of a list's queue items, so
// playing the list skips them without asking their source, and finds where the track under the
// cursor, or the first after it that can play, lands.
//
// Parameters:
//   - items: one queue item per track, in order.
//   - tracks: the tracks.
//   - cursor: the track under the cursor.
//   - gone: the check, or nil for none.
//
// Returns:
//   - []playback.Item: the items that can play, in order.
//   - int: the index of the one to start at, len of the items when none from the cursor on can.
func availableQueue(
	items []playback.Item, tracks []sources.Track, cursor int, gone goneFunc,
) ([]playback.Item, int) {
	kept := make([]playback.Item, 0, len(items))
	start := -1

	for i := range items {
		if i < len(tracks) && isGone(gone, &tracks[i]) {
			continue
		}

		if i >= cursor && start < 0 {
			start = len(kept)
		}

		kept = append(kept, items[i])
	}

	if start < 0 {
		start = len(kept)
	}

	return kept, start
}
