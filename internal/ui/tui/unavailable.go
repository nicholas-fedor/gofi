// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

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
//   - media.Availability: [media.Available] for a track not known to be held back.
func (m *Model) unavailable(key, ref string) media.Availability {
	if warmer, ok := m.warmer(key); ok && warmer.Unavailable(ref) {
		return media.Unavailable
	}

	if checker, ok := m.checker(key); ok {
		return checker.Availability(ref)
	}

	return media.Available
}
