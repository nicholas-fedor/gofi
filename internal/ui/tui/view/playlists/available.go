// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// heldBack reports whether the cursor of a playlist's detail is on a track its source lists but
// does not play in full, such as a SoundCloud preview, which enter leaves alone. A YouTube video
// found unavailable is not one: enter plays from the next video that can play.
//
// Returns:
//   - bool: whether enter plays nothing.
func (s *detail) heldBack() bool {
	return !accounts.PlaysVideos(s.album.Source) && s.list.Pos.Cursor < len(s.list.Tracks) &&
		isGone(s.gone, &s.list.Tracks[s.list.Pos.Cursor])
}

// availabilityOf returns how much of a track its source lets gofi play, through gone when there
// is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - sources.Availability: [sources.Available] without a check.
func availabilityOf(gone func(key, ref string) sources.Availability, track *sources.Track) sources.Availability {
	if gone == nil {
		return sources.Available
	}

	return gone(track.Source, track.Ref)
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
	items []playback.Item, tracks []sources.Track, cursor int, gone func(key, ref string) sources.Availability,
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

// isGone reports whether a track is known not to play in full, through gone when there is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - bool: whether it is held back.
func isGone(gone func(key, ref string) sources.Availability, track *sources.Track) bool {
	return availabilityOf(gone, track) != sources.Available
}
