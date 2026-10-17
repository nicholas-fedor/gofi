// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// goneFunc reports how much of a track its source lets gofi play: [sources.Unavailable] for one
// the source found cannot play, as [sources.Warmer]'s Unavailable reports a removed or private
// YouTube video, and the [sources.Availability] a [sources.AvailabilityChecker] reports, such as
// a SoundCloud track served as a preview alone.
type goneFunc func(key, ref string) sources.Availability

// unavailableCopy reads in place of the length of a YouTube search's video, and of a queue
// entry's, that cannot play. No board shows it.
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

// checker returns the source with key when its listings keep the tracks it cannot play in full.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - sources.AvailabilityChecker: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The source is found by the optional interface it implements.
func (m *Model) checker(key string) (sources.AvailabilityChecker, bool) {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil, false
	}

	for _, part := range []any{src.Searcher, src.Lists} {
		if checker, is := part.(sources.AvailabilityChecker); is {
			return checker, true
		}
	}

	return nil, false
}

// unavailable reports how much of a track its source lets gofi play: unavailable for a track
// the source found cannot play, and what a source that keeps such tracks in its listings says
// of it otherwise. It asks the source, which sends no request.
//
// Parameters:
//   - key: the track's source.
//   - ref: the track.
//
// Returns:
//   - sources.Availability: [sources.Available] for a track not known to be held back.
func (m *Model) unavailable(key, ref string) sources.Availability {
	if warmer, ok := m.warmer(key); ok && warmer.Unavailable(ref) {
		return sources.Unavailable
	}

	if checker, ok := m.checker(key); ok {
		return checker.Availability(ref)
	}

	return sources.Available
}

// isGone reports whether a track is known not to play in full, through gone when there is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - bool: whether it is held back.
func isGone(gone goneFunc, track *sources.Track) bool {
	return availabilityOf(gone, track) != sources.Available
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
func availabilityOf(gone goneFunc, track *sources.Track) sources.Availability {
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

// heldBack reports whether the cursor of a playlist's detail is on a track its source lists but
// does not play in full, such as a SoundCloud preview, which enter leaves alone. A YouTube video
// found unavailable is not one: enter plays from the next video that can play.
//
// Returns:
//   - bool: whether enter plays nothing.
func (s *albumDetailState) heldBack() bool {
	return s.playlist && !videoSource(s.album.Source) && s.pos.Cursor < len(s.tracks) &&
		isGone(s.gone, &s.tracks[s.pos.Cursor])
}
