// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// Tracks table columns, from the 120x36 design board.
const (
	// trackShares is the room between the title and the length, in shares: the 85 cells the
	// title, the artist and the album take on the 120x36 board, each with the gap after it.
	trackShares = 85
	// trackTitleShares is the title's part of trackShares.
	trackTitleShares = 32
	// trackArtistShares is the artist's part of trackShares. The album takes the rest.
	trackArtistShares = 25
	// trackSortLabel names the order of the listing: the local files by each track's own artist,
	// as the Artist column shows it, and a server's tracks in the server's own order, as
	// [sources.TrackBrowser] describes.
	trackSortLabel = "Artist"
	// trackLoadingCopy follows style.GlyphLoading while the first page loads, before the name of the
	// source.
	trackLoadingCopy = " loading tracks from "
	// trackUnlistedCopy is the note of a source that lists no tracks, before its name.
	trackUnlistedCopy = "no track listing on "
	// noTracksCopy is the one row of a listing that holds no tracks. No board shows it.
	noTracksCopy = "No tracks yet"
)

// drawTracks draws the Tracks panel and its visible rows, and the source or sort menu above them
// while it is open. The artist and the album take the body text and only the length is muted, as the
// 120x36 board shows them. It changes nothing in the state: the update loop keeps the scroll
// position, and drawing only makes sure the cursor row shows. A click on a row selects it, a
// double-click plays it, and a click on the source picker opens the source menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing track.
//   - vw: the TUI state, which holds the Tracks view, the source and sort menus and which tracks
//     are favorites.
//   - pal: the styles to draw with.
func drawTracks(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	state, menu, marks := vw.tracks, &vw.menu, &vw.marks
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := paging.Position{
		Cursor: state.pos.Cursor,
		Offset: paging.Scrolled(state.pos.Offset, state.pos.Cursor, visible, state.tracks.Bound()),
	}

	spec := tracksPanel(state, vw, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	playing, _ := st.NowPlaying()
	columns := trackColumns(&inside)

	tbl := table.Table{
		Columns:   columns,
		Rows:      trackRows(state, pos.Offset, visible, &playing, marks, pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    len(columns) - 1,
	}

	table.Draw(cv, &inside, &tbl, pal)
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return trackRowZone{index: index} })
	markSourcePicker(cv, area, &spec)

	switch {
	case menu.open:
		drawSourceMenu(cv, area, sourcePickerCol(area, &spec), menu, pal)
	case vw.sort.open:
		drawSortMenu(cv, area, sortPickerCol(area, &spec), vw.sort.trackNames(), &vw.sort, pal)
	default:
		// No menu is open.
	}
}

// tracksPanel describes the Tracks panel borders: the count of the listing, the source and sort
// pickers, and the visible range. A wide panel names both pickers, as the Albums panel does.
//
// Parameters:
//   - state: the Tracks view.
//   - vw: the TUI state, whose source and sort menus color their pickers while they are open.
//   - width: the width of the panel, including its border.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel's title, count, menus and footer.
func tracksPanel(state *trackState, vw *view, width, first, visible int, pal *style.Palette) style.Panel {
	length, _ := state.tracks.Length()
	count := countText(state.tracks)

	return style.Panel{
		Title:      tabTracks.title(),
		Count:      count,
		Footer:     rangeText(first, visible, length, count),
		Background: theme.Background,
		Toolbar:    nil,
		Menus:      trackMenus(state, vw, width, pal),
		CountCells: 0,
		Dashes:     0,
		Focused:    true,
	}
}

// trackMenus returns the pickers in the Tracks panel's top border: the source, then the order, or
// Favorites only, with their names in a wide panel. The separator takes the muted color of the
// pickers, as the 120x36 board shows it, and the sort picker the accent while its menu is open.
//
// Parameters:
//   - state: the Tracks view, whose source is the display name of the source, or "" before the
//     view lists any.
//   - vw: the TUI state, whose source and sort menus color their pickers while they are open.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers, or nil before the view lists a source.
func trackMenus(state *trackState, vw *view, width int, pal *style.Palette) []style.Segment {
	if state.source == "" {
		return nil
	}

	picker := pal.Style(theme.TextMuted, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	order, orderStyle := trackSortLabel, picker
	if state.favorites {
		order = favoritesOnlyCopy
	}

	if vw.sort.open {
		orderStyle = pal.Style(theme.Accent, theme.Background, false)
	}

	menus := []style.Segment{
		sourcePicker(state.source, &vw.menu, pal),
		{Style: picker, Text: style.Separator},
		{Style: orderStyle, Text: order + style.MenuArrow},
	}

	if wide(width) {
		menus = slices.Insert(menus, len(menus)-1, style.Segment{Style: label, Text: sortPrefix})
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: sourcePrefix})
	}

	return menus
}

// trackColumns lays out the Tracks table for a panel whose inside is area. The length keeps to
// the right edge, and the title, the artist and the album share the room left of it in the
// proportions of the 120x36 board.
//
// Parameters:
//   - area: the inside of the panel.
//
// Returns:
//   - []table.Column: the title, artist, album and length columns, in the order of a row's cells.
func trackColumns(area *layout.Rect) []table.Column {
	// The length ends one cell before the border, as the rule below the header does.
	lengthCol := area.Col + area.Width - 1 - table.LengthWidth
	titleCol := area.Col + layout.Margin
	room := max(lengthCol-titleCol, 0)
	artistCol := titleCol + room*trackTitleShares/trackShares
	albumCol := artistCol + room*trackArtistShares/trackShares

	return []table.Column{
		{Title: "Title", Col: titleCol, Width: max(artistCol-layout.Margin-titleCol, 0), AlignRight: false},
		{Title: "Artist", Col: artistCol, Width: max(albumCol-layout.Margin-artistCol, 0), AlignRight: false},
		{Title: "Album", Col: albumCol, Width: max(lengthCol-table.LengthGap-albumCol, 0), AlignRight: false},
		{Title: table.LengthTitle, Col: lengthCol, Width: table.LengthWidth, AlignRight: true},
	}
}

// trackRows returns the visible rows of the Tracks view. A source that could not be connected
// shows the failure, and one that lists no tracks shows the note that says so. Otherwise the
// rows are the listing's.
//
// Parameters:
//   - state: the Tracks view.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - playing: the current item, or the zero item, which marks the playing track.
//   - marks: which tracks are favorites.
//   - pal: the styles of the rows that hold no track.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down, or nil before the view lists a
//     source.
func trackRows(
	state *trackState, first, visible int, playing *playback.Item, marks *favoriteMarks, pal *style.Palette,
) []table.Row {
	switch {
	case state.gen == 0:
		return nil
	case state.down != nil:
		return []table.Row{table.FailedRow(pal)}
	case state.lister == nil:
		return []table.Row{trackUnlistedRow(state.source, pal)}
	default:
		return listedTracks(state, first, visible, playing, marks, pal)
	}
}

// listedTracks returns the visible rows of a source's track listing.
//
// A loaded track shows its row. A track still loading shows a dim ellipsis. While nothing has
// loaded, one row says the source is loading. After a failure, the first row that did not load
// says so, and the rows after it stay blank. Rows past the end of the listing stay blank.
//
// Parameters:
//   - state: the Tracks view, which holds the tracks and the name of their source.
//   - first: the first visible row.
//   - visible: how many rows fit.
//   - playing: the current item, or the zero item.
//   - marks: which tracks are favorites.
//   - pal: the styles of the rows that hold no track.
//
// Returns:
//   - []table.Row: the rows, from the first visible one down.
func listedTracks(
	state *trackState, first, visible int, playing *playback.Item, marks *favoriteMarks, pal *style.Palette,
) []table.Row {
	win := state.tracks
	length, more := win.Length()
	rows := make([]table.Row, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		track, ok := win.Row(i)

		switch {
		case ok:
			row := trackTableRow(&track, playing)

			row.Favorite = marks.track(&track)

			rows = append(rows, row)
		case length == 0 && !more:
			return append(rows, table.EmptyRow(noTracksCopy, pal))
		case i >= length && !more:
			return rows
		case win.Err() != nil:
			return append(rows, table.FailedRow(pal))
		case length == 0:
			return append(rows, trackLoadingRow(state.source, pal))
		default:
			rows = append(rows, table.Row{
				Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true, Favorite: false,
			})
		}
	}

	return rows
}

// trackTableRow returns the table row of a loaded track.
//
// Parameters:
//   - track: the track.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item is the track from the same source. The
//     same song in another source's list is not marked.
func trackTableRow(track *sources.Track, playing *playback.Item) table.Row {
	return table.Row{
		Cells:    []string{track.Title, track.Artist, track.Album, trackLength(track.Duration)},
		Note:     nil,
		Playing:  playing.Source == track.Source && playing.Ref == track.Ref,
		Pending:  false,
		Favorite: false,
	}
}

// trackLoadingRow returns the row shown while the first page of tracks loads.
//
// Parameters:
//   - source: the display name of the source the tracks load from.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Row: the row.
func trackLoadingRow(source string, pal *style.Palette) table.Row {
	return table.Row{Cells: nil, Note: []style.Segment{
		{Style: pal.Style(theme.Accent, theme.Background, false), Text: style.GlyphLoading},
		{
			Style: pal.Style(theme.TextMuted, theme.Background, false),
			Text:  trackLoadingCopy + source + style.GlyphPending,
		},
	}, Playing: false, Pending: false, Favorite: false}
}

// trackUnlistedRow returns the row shown for a source that lists no tracks, such as a plain
// Subsonic server. It is a note, not a failure.
//
// Parameters:
//   - source: the display name of the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - table.Row: the row.
func trackUnlistedRow(source string, pal *style.Palette) table.Row {
	return table.Row{Cells: nil, Note: []style.Segment{
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: trackUnlistedCopy + source},
	}, Playing: false, Pending: false, Favorite: false}
}
