// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// drawDetail draws the album detail panel:
//   - the album's cover.
//   - its title, marked when it is a favorite.
//   - its artist and its meta row.
//   - the buttons.
//   - its tracks with their numbers and lengths, each marked when it is a favorite.
//
// The track count and the album length sit in the bottom border. It changes nothing in state:
// drawing only makes sure the cursor row shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, whose current item marks the track that plays when it comes
//     from the album's source, which rows are favorites, and the covers.
//   - pal: the styles to draw with.
func (s *State) drawDetail(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	album, list := &s.detail.album, &s.detail.list
	numbers := caption.TrackNumbers(list.Tracks)
	playing, _ := frame.Playback.CurrentItem()

	page := detail.Page{
		Cover:   frame.Covers.Cover(album.Source, album.Ref, detail.Tile(), pal.Theme.Color(theme.Background)),
		List:    list,
		Columns: func(part *layout.Rect) table.Table { return detail.TrackTable(part, numbers) },
		Row: func(at int) table.Row {
			row := detail.TrackRow(numbers[at], &list.Tracks[at], playing.IsTrack(&list.Tracks[at]))

			row.Favorite = frame.Marks.Track(&list.Tracks[at])

			return row
		},
		Title:    album.Title,
		Footer:   detailFooter(album, list),
		Artist:   album.Artist,
		Meta:     detailMeta(album, list),
		Encoding: caption.Encoding(detail.SharedFormat(list.Tracks)),
		Hint:     detail.BackHint,
		Loading:  table.LoadingTracks,
		Empty:    "",
		Favorite: frame.Marks.Album(album),
	}

	detail.DrawPage(cv, area, &page, pal)
}
