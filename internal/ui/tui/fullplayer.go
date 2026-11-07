// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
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
//   - chrome.Playing: what the players show.
func (vw *view) playing(st *playback.State, surface color.Color) chrome.Playing {
	shown := chrome.Playing{
		State: st, Icons: vw.artwork.Icons(), Cover: vw.artwork.Playing(st, chrome.PlayerTile(), surface),
		Source: chrome.SourceName{Name: "", Mark: "", Tone: ""}, Mark: vw.marks.Playing(st), Cursor: vw.cursor,
	}

	item, ok := st.NowPlaying()
	if !ok {
		return shown
	}

	name, status := accounts.SourceLabel(item.Source), unlistedStatus(item.Source)

	for i := range vw.lineup {
		if vw.lineup[i].Key == item.Source {
			name, status = vw.lineup[i].Name, vw.lineup[i].Status

			break
		}
	}

	look := sourcecard.Listed(status)

	shown.Source = chrome.SourceName{Name: name, Mark: look.Mark, Tone: look.Tone}

	return shown
}
