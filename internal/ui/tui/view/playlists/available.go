// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// heldBack reports whether the cursor of a playlist's detail is on a track its source lists but
// does not play in full, such as a SoundCloud preview. Enter leaves such a track alone. A YouTube
// video found unavailable is not one: enter plays from the next video that can play.
//
// Returns:
//   - bool: whether enter plays nothing.
func (s *openPlaylist) heldBack() bool {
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
//   - media.Availability: [media.Available] without a check.
func availabilityOf(gone func(key, ref string) media.Availability, track *media.Track) media.Availability {
	if gone == nil {
		return media.Available
	}

	return gone(track.Source, track.Ref)
}

// isGone reports whether a track is known not to play in full, through gone when there is one.
//
// Parameters:
//   - gone: the check, or nil for none.
//   - track: the track.
//
// Returns:
//   - bool: whether it is held back.
func isGone(gone func(key, ref string) media.Availability, track *media.Track) bool {
	return availabilityOf(gone, track) != media.Available
}
