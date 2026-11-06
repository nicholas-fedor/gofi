// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// warmer returns the source with key when it warms its items and knows which cannot play.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Warmer: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The connection holds its warmer as the interface.
func (m *Model) warmer(key string) (source.Warmer, bool) {
	src, ok := m.lineup.ByKey(key)
	if !ok || src.Warm == nil {
		return nil, false
	}

	return src.Warm, true
}

// checker returns the source with key when its listings keep the tracks it cannot play in full.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.AvailabilityChecker: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The connection holds its checker as the interface.
func (m *Model) checker(key string) (source.AvailabilityChecker, bool) {
	src, ok := m.lineup.ByKey(key)
	if !ok || src.Avail == nil {
		return nil, false
	}

	return src.Avail, true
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
