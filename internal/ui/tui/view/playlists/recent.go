// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Copy and layout of the Recently played detail, from its board.
const (
	// playedTitle heads the column of when each play started.
	playedTitle = "Played"
	// playedWidth is the width of the Played column, which holds 14 Aug 2025.
	playedWidth = 11
	// playsNoun counts the plays in the detail's meta row, as in 1,204 plays.
	playsNoun = "play"
	// noPlaysCopy is the one row of a history with no plays. No board shows it.
	noPlaysCopy = "No plays yet"
)

// playOrigins names the source of each play as the Recently played detail shows it: the source's
// name as the sidebar lists it, or why the play cannot play.
//
// Parameters:
//   - plays: the plays.
//   - name: names a source as the sidebar lists it.
//
// Returns:
//   - []string: one name per play.
func playOrigins(plays *library.Plays, name func(key string) string) []string {
	origins := make([]string, 0, len(plays.Plays))

	for i := range plays.Plays {
		found := availability.Available
		if i < len(plays.Found) {
			found = plays.Found[i]
		}

		origins = append(origins, originName(found, plays.Plays[i].Source, name))
	}

	return origins
}

// playIcon returns the icon of a play: a station's for a station's play and a track's for any
// other, as the sidebar shows the Radio and Tracks views.
//
// Parameters:
//   - key: the key of the play's source.
//
// Returns:
//   - string: the icon.
func playIcon(key string) string {
	if key == source.RadioKey {
		return style.IconRadio
	}

	return style.IconTracks
}
