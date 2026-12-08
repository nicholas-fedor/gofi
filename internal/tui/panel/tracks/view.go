// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favorite reports whether a track is a favorite.
type favorite func(track *catalog.Track) bool

// title names the Tracks view and its panel, from the 120x36 design board.
const title = "Tracks"

// Tracks table columns, from the 120x36 design board.
const (
	// shares is the room between the title and the length, in shares: the 85 cells the
	// title, the artist and the album take on the 120x36 board, each with the gap after it.
	shares = 85
	// titleShares is the title's part of the 85 shares.
	titleShares = 32
	// artistShares is the artist's part of the 85 shares. The album takes the rest.
	artistShares = 25
	// loadingCopy follows style.GlyphLoading while the first page loads, before the name of the
	// source.
	loadingCopy = " loading tracks from "
	// unlistedCopy is the note of a source that lists no tracks, before its name.
	unlistedCopy = "no track listing on "
	// noTracksCopy is the one row of a listing with no tracks. No board shows it.
	noTracksCopy = "No tracks yet"
)

// The places of the Tracks table's cells in a row.
const (
	// cellTitle is the title's cell.
	cellTitle = iota
	// cellArtist is the artist's cell.
	cellArtist
	// cellAlbum is the album's cell.
	cellAlbum
	// cellLength is the length's cell.
	cellLength
)

// Draw draws the Tracks panel and its visible rows, with the source and sort pickers in its top
// border once the view lists a source. A wide panel labels the pickers. The artist and the album
// take the body text and only the length is muted, as the 120x36 board shows them. The open
// source or sort menu hangs over the panel under its picker. Drawing changes nothing in the
// state: the update loop keeps the scroll position, and drawing only makes sure the cursor row
// shows. The title of the column the listing is ordered by carries an arrow, unless the favorites
// list alone. A click on a row selects it, a double-click plays it, and a click on a picker opens
// its menu. A click on a column's title lists in its order, where the source offers it, and the
// sort picker takes clicks while its menu has more than one entry.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing track, and which tracks are favorites.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	var menus []style.Segment

	if s.source != "" {
		menus = s.pickers.Segments(s.source, s.sortText(), area.Width, pal)
	}

	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := s.list.Visible(visible)

	spec := panelOf(s, menus, pos.Offset, visible)
	inside := style.DrawPanel(cv, area, &spec, pal)
	playing, _ := frame.Playback.NowPlaying()
	cols := columnsOf(&inside)

	if !s.favorites {
		cols = arrowed(cols, &s.order)
	}

	tbl := table.Table{
		Columns:   cols,
		Rows:      rowsOf(s, pos.Offset, visible, &playing, frame.Marks.Track, pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    len(cols) - 1,
	}

	table.Draw(cv, &inside, &tbl, pal)
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return rowZone{Index: index} })
	markColumns(cv, inside.Row, cols, &s.order)
	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: table.Gutter(&inside), First: pos.Offset, Visible: visible,
		Total: s.list.Extent(), Focused: !pal.Blurred,
	}, pal)
	s.pickers.Draw(cv, area, menus, pal)
}

// panelOf describes the Tracks panel borders: the count of the listing, the pickers, and the
// visible range.
//
// Parameters:
//   - state: the Tracks view.
//   - menus: the source and sort pickers, or nil before the view lists a source.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//
// Returns:
//   - style.Panel: the panel's title, count, menus and footer.
func panelOf(state *State, menus []style.Segment, first, visible int) style.Panel {
	length, _ := state.list.Length()
	count := state.list.Count()

	return style.Panel{
		Title:      title,
		Count:      count,
		Picked:     caption.Selected(state.list.Selection.Len()),
		Footer:     paging.RangeText(first, visible, length, count),
		Background: theme.Background,
		Toolbar:    nil,
		Menus:      menus,
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}
}

// columnsOf lays out the Tracks table for a panel whose inside is area. The length keeps to
// the right edge, and the title, the artist and the album share the room left of it in the
// proportions of the 120x36 board.
//
// Parameters:
//   - area: the inside of the panel.
//
// Returns:
//   - []table.Column: the title, artist, album and length columns, in the order of a row's cells.
func columnsOf(area *layout.Rect) []table.Column {
	// The length ends one cell before the border, as the rule below the header does.
	lengthCol := area.Col + area.Width - 1 - table.LengthWidth
	titleCol := area.Col + layout.Margin
	room := max(lengthCol-titleCol, 0)
	artistCol := titleCol + room*titleShares/shares
	albumCol := artistCol + room*artistShares/shares

	return []table.Column{
		{Title: "Title", Col: titleCol, Width: max(artistCol-layout.Margin-titleCol, 0), AlignRight: false},
		{Title: "Artist", Col: artistCol, Width: max(albumCol-layout.Margin-artistCol, 0), AlignRight: false},
		{Title: "Album", Col: albumCol, Width: max(lengthCol-table.LengthGap-albumCol, 0), AlignRight: false},
		{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
	}
}

// rowsOf returns the visible rows of the Tracks view. A source that could not be connected
// shows the failure, and one that lists no tracks shows the note that says so. Otherwise the
// rows are the listing's: a loaded track shows its row, and while nothing has loaded one row says
// the source is loading. After a failure, the first row that did not load says so. A listing
// with no tracks shows one row that says so.
//
// Parameters:
//   - state: the Tracks view.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - playing: the current item, or the zero item, which marks the playing track.
//   - favorite: which tracks are favorites.
//   - pal: the styles of the rows that show no track.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down, or nil before the view lists a
//     source.
func rowsOf(
	state *State, first, visible int, playing *queue.Item, favorite favorite, pal *style.Palette,
) []table.Row {
	switch {
	case state.list.Gen() == 0:
		return nil
	case state.down != nil:
		return []table.Row{table.FailedRow(pal)}
	case !state.list.Lists():
		return []table.Row{unlistedRow(state.source, pal)}
	default:
		ends := list.Ends{
			Loading: loadingRow(state.source, pal), Empty: table.EmptyRow(noTracksCopy, pal),
			Failed: table.FailedRow(pal), Last: nil,
		}

		return state.list.Rows(first, visible, func(track *catalog.Track) table.Row {
			row := trackRow(track, playing)

			row.Favorite = favorite(track)

			return row
		}, &ends)
	}
}

// trackRow returns the table row of a loaded track.
//
// Parameters:
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item is the track from the same source. The
//     same song in another source's list is not marked.
func trackRow(track *catalog.Track, playing *queue.Item) table.Row {
	return table.Row{
		Cells:    []string{track.Title, track.Artist, track.Album, format.Length(track.Duration)},
		Tag:      "",
		Note:     nil,
		Playing:  playing.IsTrack(track),
		Pending:  false,
		Favorite: false, Failed: false, Selected: false,
	}
}

// loadingRow returns the row shown while the first page of tracks loads.
//
// Parameters:
//   - source: the display name of the source the tracks load from.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Row: the row.
func loadingRow(source string, pal *style.Palette) table.Row {
	return table.Row{Cells: nil, Tag: "", Note: []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{
			Style: pal.Style(theme.TextMuted, theme.Background, false),
			Text:  loadingCopy + source + style.GlyphPending,
		},
	}, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false}
}

// unlistedRow returns the row shown for a source that lists no tracks, such as a plain
// Subsonic server. The row is a muted note with its failure mark unset.
//
// Parameters:
//   - source: the display name of the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Row: the row.
func unlistedRow(source string, pal *style.Palette) table.Row {
	return table.Row{Cells: nil, Tag: "", Note: []style.Segment{
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: unlistedCopy + source},
	}, Playing: false, Pending: false, Favorite: false, Failed: false, Selected: false}
}
