// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
	"github.com/nicholas-fedor/gofi/internal/tui/player/full"
)

// playing returns what the players show beside the playback state: the favorite mark after the
// current item's title, the mode icons, the current track's cover, the up next cursor, and how the
// current item's source is named. A source the sidebar does not list is named by its kind, with
// the connected mark for internet radio and the unchecked mark for any other source.
//
// Parameters:
//   - st: the playback state.
//   - surface: the color of the panel behind the cover.
//
// Returns:
//   - player.Playing: what the players show.
func (vw *view) playing(st *playback.State, surface color.Color) player.Playing {
	shown := player.Playing{
		State: st, Icons: vw.artwork.Icons(), Cover: vw.artwork.Playing(st, full.PlayerTile(), surface),
		Source: player.SourceName{Name: "", Mark: "", Tone: ""}, Mark: vw.panel.Marks().Playing(st),
		Cursor: vw.upNext.Cursor(),
	}

	item, ok := st.NowPlaying()
	if !ok {
		return shown
	}

	name, status, listed := "", sourcelist.UnlistedStatus(item.Source), false

	for i := range vw.lineup {
		if vw.lineup[i].Key == item.Source {
			name, status, listed = vw.lineup[i].Name, vw.lineup[i].Status, true

			break
		}
	}

	if !listed {
		name = accounts.SourceLabel(item.Source, vw.kinds)
	}

	look := sourcecard.Listed(status)

	shown.Source = player.SourceName{Name: name, Mark: look.Mark, Tone: look.Tone}

	return shown
}
