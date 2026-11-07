// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Warmer returns the source with a key when it warms its items and knows which cannot play.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Warmer: the source.
//   - bool: whether it is one.
//
//nolint:ireturn // The connection holds its warmer as the interface.
func (s *Lineup) Warmer(key string) (source.Warmer, bool) {
	src, ok := s.ByKey(key)
	if !ok || src.Warm == nil {
		return nil, false
	}

	return src.Warm, true
}

// Availability reports how much of a track its source lets gofi play: unavailable for a track
// the source found cannot play, and what a source that keeps such tracks in its listings says of
// it otherwise. It asks the source, which sends no request.
//
// Parameters:
//   - key: the track's source.
//   - ref: the track.
//
// Returns:
//   - catalog.Availability: [catalog.Available] for a track not known to be held back.
func (s *Lineup) Availability(key, ref string) catalog.Availability {
	src, ok := s.ByKey(key)

	switch {
	case !ok:
		return catalog.Available
	case src.Warm != nil && src.Warm.Unavailable(ref):
		return catalog.Unavailable
	case src.Avail != nil:
		return src.Avail.Availability(ref)
	default:
		return catalog.Available
	}
}

// ArtFetcher returns the source with a key when it fetches album covers.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.ArtFetcher: the source, or nil for a source the lineup does not list, such as
//     internet radio, or one that fetches no covers.
//
//nolint:ireturn // The connection holds its fetcher as the interface.
func (s *Lineup) ArtFetcher(key string) source.ArtFetcher {
	src, ok := s.ByKey(key)
	if !ok {
		return nil
	}

	return src.Art
}
