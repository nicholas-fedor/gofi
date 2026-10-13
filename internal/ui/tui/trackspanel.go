// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
	// trackLoadingCopy follows glyphLoading while the first page loads, before the name of the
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
func drawTracks(cv *canvas.Canvas, area *rect, st *playback.State, vw *view, pal *palette) {
	state, menu, marks := vw.tracks, &vw.menu, &vw.marks
	visible := area.height - borderCells - headerRows
	pos := list{
		cursor: state.pos.cursor, offset: scrolled(state.pos.offset, state.pos.cursor, visible, state.tracks.bound()),
	}

	spec := tracksPanel(state, vw, area.width, pos.offset, visible, pal)
	inside := drawPanel(cv, area, &spec, pal)
	playing, _ := current(st)
	columns := trackColumns(&inside)

	tbl := table{
		columns:   columns,
		rows:      trackRows(state, pos.offset, visible, &playing, marks, pal),
		markerCol: inside.col,
		cursor:    pos.cursor - pos.offset,
		others:    len(columns) - 1,
	}

	drawTable(cv, &inside, &tbl, pal)
	markTableRows(cv, &inside, &tbl, pos.offset, func(index int) any { return trackRowZone{index: index} })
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
//   - panelSpec: the panel's title, count, menus and footer.
func tracksPanel(state *trackState, vw *view, width, first, visible int, pal *palette) panelSpec {
	length, _ := state.tracks.length()
	count := countText(state.tracks)

	return panelSpec{
		title:      tabTracks.title(),
		count:      count,
		footer:     rangeText(first, visible, length, count),
		background: theme.Background,
		toolbar:    nil,
		menus:      trackMenus(state, vw, width, pal),
		countCells: 0,
		dashes:     0,
		focused:    true,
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
//   - []segment: the pickers, or nil before the view lists a source.
func trackMenus(state *trackState, vw *view, width int, pal *palette) []segment {
	if state.source == "" {
		return nil
	}

	picker := pal.style(theme.TextMuted, theme.Background, false)
	label := pal.style(theme.TextDim, theme.Background, false)

	order, orderStyle := trackSortLabel, picker
	if state.favorites {
		order = favoritesOnlyCopy
	}

	if vw.sort.open {
		orderStyle = pal.style(theme.Accent, theme.Background, false)
	}

	menus := []segment{
		sourcePicker(state.source, &vw.menu, pal),
		{style: picker, text: separator},
		{style: orderStyle, text: order + menuArrow},
	}

	if wide(width) {
		menus = slices.Insert(menus, len(menus)-1, segment{style: label, text: sortPrefix})
		menus = slices.Insert(menus, 0, segment{style: label, text: sourcePrefix})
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
//   - []column: the title, artist, album and length columns, in the order of a row's cells.
func trackColumns(area *rect) []column {
	// The length ends one cell before the border, as the rule below the header does.
	lengthCol := area.col + area.width - 1 - lengthWidth
	titleCol := area.col + margin
	room := max(lengthCol-titleCol, 0)
	artistCol := titleCol + room*trackTitleShares/trackShares
	albumCol := artistCol + room*trackArtistShares/trackShares

	return []column{
		{title: "Title", col: titleCol, width: max(artistCol-margin-titleCol, 0), alignRight: false},
		{title: "Artist", col: artistCol, width: max(albumCol-margin-artistCol, 0), alignRight: false},
		{title: "Album", col: albumCol, width: max(lengthCol-lengthGap-albumCol, 0), alignRight: false},
		{title: lengthTitle, col: lengthCol, width: lengthWidth, alignRight: true},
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
//   - []tableRow: the rows, from the first visible one down, or nil before the view lists a
//     source.
func trackRows(
	state *trackState, first, visible int, playing *playback.Item, marks *favoriteMarks, pal *palette,
) []tableRow {
	switch {
	case state.gen == 0:
		return nil
	case state.down != nil:
		return []tableRow{failedRow(pal)}
	case state.lister == nil:
		return []tableRow{trackUnlistedRow(state.source, pal)}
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
//   - []tableRow: the rows, from the first visible one down.
func listedTracks(
	state *trackState, first, visible int, playing *playback.Item, marks *favoriteMarks, pal *palette,
) []tableRow {
	win := state.tracks
	length, more := win.length()
	rows := make([]tableRow, 0, max(visible, 0))

	for i := first; i < first+visible; i++ {
		track, ok := win.row(i)

		switch {
		case ok:
			row := trackTableRow(&track, playing)

			row.favorite = marks.track(&track)

			rows = append(rows, row)
		case length == 0 && !more:
			return append(rows, emptyRow(noTracksCopy, pal))
		case i >= length && !more:
			return rows
		case win.err != nil:
			return append(rows, failedRow(pal))
		case length == 0:
			return append(rows, trackLoadingRow(state.source, pal))
		default:
			rows = append(rows, tableRow{
				cells: []string{glyphPending}, note: nil, playing: false, pending: true, favorite: false,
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
//   - tableRow: the row, marked when the current item is the track from the same source. The
//     same song in another source's list is not marked.
func trackTableRow(track *sources.Track, playing *playback.Item) tableRow {
	return tableRow{
		cells:    []string{track.Title, track.Artist, track.Album, trackLength(track.Duration)},
		note:     nil,
		playing:  playing.Source == track.Source && playing.Ref == track.Ref,
		pending:  false,
		favorite: false,
	}
}

// trackLoadingRow returns the row shown while the first page of tracks loads.
//
// Parameters:
//   - source: the display name of the source the tracks load from.
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row.
func trackLoadingRow(source string, pal *palette) tableRow {
	return tableRow{cells: nil, note: []segment{
		{style: pal.style(theme.Accent, theme.Background, false), text: glyphLoading},
		{style: pal.style(theme.TextMuted, theme.Background, false), text: trackLoadingCopy + source + glyphPending},
	}, playing: false, pending: false, favorite: false}
}

// trackUnlistedRow returns the row shown for a source that lists no tracks, such as a plain
// Subsonic server. It is a note, not a failure.
//
// Parameters:
//   - source: the display name of the source.
//   - pal: the styles to draw with.
//
// Returns:
//   - tableRow: the row.
func trackUnlistedRow(source string, pal *palette) tableRow {
	return tableRow{cells: nil, note: []segment{
		{style: pal.style(theme.TextMuted, theme.Background, false), text: trackUnlistedCopy + source},
	}, playing: false, pending: false, favorite: false}
}
