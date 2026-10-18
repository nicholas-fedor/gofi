// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Favorites reports which of the album and the tracks the album detail shows are favorites.
type Favorites interface {
	// Album reports whether an album is a favorite.
	Album(album *sources.Album) bool
	// Track reports whether a track is a favorite.
	Track(track *sources.Track) bool
}

// Look is what the album detail draws with beside the playback state and its own state: which
// of the album and its tracks are favorites, and the album's cover.
type Look struct {
	// Favorites reports whether the album and each track are favorites.
	Favorites Favorites
	// Cover is the album's cover, or nil while the placeholder shows.
	Cover *artwork.Tile
}

// Draw draws the album detail panel: the album's cover, its title, marked when it is a
// favorite, its artist and its meta row, the buttons, and its tracks with their numbers and
// lengths, each marked when it is a favorite. The track count and the album length sit in the
// bottom border. It changes nothing in state: drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, whose current item marks the track that plays when it comes from
//     the album's source.
//   - state: the album detail.
//   - look: which of the album and its tracks are favorites, and the album's cover.
//   - pal: the styles to draw with.
func Draw(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, state *State, look *Look, pal *style.Palette,
) {
	album, list := &state.album, &state.list
	numbers := format.TrackNumbers(list.Tracks)
	playing, _ := st.CurrentItem()

	page := Page{
		Cover:   look.Cover,
		List:    list,
		Columns: func(part *layout.Rect) table.Table { return TrackTable(part, numbers) },
		Row: func(at int) table.Row {
			row := TrackRow(numbers[at], &list.Tracks[at], &playing)

			row.Favorite = look.Favorites.Track(&list.Tracks[at])

			return row
		},
		Title:    album.Title,
		Footer:   footer(album, list),
		Artist:   album.Artist,
		Meta:     meta(album, list),
		Encoding: format.Encoding(SharedFormat(list.Tracks)),
		Hint:     BackHint,
		Loading:  table.LoadingTracks,
		Empty:    "",
		Favorite: look.Favorites.Album(album),
	}

	DrawPage(cv, area, &page, pal)
}
