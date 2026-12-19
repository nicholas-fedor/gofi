// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// look is what the Playlists listing draws with beside the playback state and its own state: the
// source and sort pickers in the top border and the covers of the grid's cards.
type look struct {
	// cover returns the cover of a grid's card, or nil while the placeholder shows.
	cover func(playlist *catalog.Playlist) *artwork.Tile
	// menus are the source and sort pickers of the listing's top border.
	menus []style.Segment
}

// Playlists table, from the 120x36 Playlists boards.
const (
	// title is the Playlists view's name and its panel's title.
	title = "Playlists"
	// helpTitle heads the view's keys in the help overlay.
	helpTitle = "PLAYLISTS"
	// countCells is how many cells the playlist count keeps free in the title. It is the cells the
	// album count keeps, less the three that "Playlists" is longer than "Albums". That way the
	// toolbar keeps its place, as the boards show.
	countCells = 3
	// videosWidth is the width of the track or video count column, which holds 1,287 under its
	// title.
	videosWidth = 6
	// videosTitle heads the count column of a YouTube source's playlists.
	videosTitle = "Videos"
	// tracksTitle heads the count column of any other source's playlists.
	tracksTitle = "Tracks"
	// lengthWidth is the width of a playlist's length in hours, minutes and seconds, such as
	// 98:41:12, with a cell to spare for a hundred hours.
	lengthWidth = 9
	// loadingCopy follows style.GlyphLoading while the first playlists load, before the name of
	// the source. No board shows it.
	loadingCopy = " loading playlists from "
	// noPlaylistsCopy is the one row of a listing that has no playlists, such as gofi's before
	// the first playlist or YouTube's with no account.
	noPlaylistsCopy = "No playlists yet"
)

// The places of the playlists table's cells in a row.
const (
	// cellName is the playlist's name.
	cellName = 0
	// cellCount is the playlist's track or video count, after its owner.
	cellCount = 2
)

// Draw draws the panel of the Playlists view.
//
// It draws the playlist detail while it is open. Otherwise it draws the grid while it is on, or the
// list, with the list and grid toggle and the source and sort pickers in the top border, and the
// open menu over the panel. The sort picker shows the order the source lists in. Drawing changes
// nothing in the state. The update loop keeps the scroll position, and drawing only makes sure the
// cursor row shows. A click on a row or a card selects it and a double-click opens it. A click on
// the toggle shows the list or the grid, and one on a picker opens its menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing playlist or track, which tracks are
//     favorites, and the covers.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, pal *style.Palette) {
	bg := pal.Theme.Color(theme.Background)
	order := caption.PlaylistSortName(s.order.InUse(), countTitle(s.key, s.deps.Kinds))
	drawn := look{
		cover: func(playlist *catalog.Playlist) *artwork.Tile {
			return frame.Covers.Cover(playlist.Source, playlist.Ref, grid.CardTile(), bg)
		},
		menus: s.pickers.Segments(s.source, order, area.Width, pal),
	}

	if spec, listed := s.panel(cv, area, frame, &drawn, pal); listed {
		s.pickers.Draw(cv, area, spec.Menus, pal)
	}
}

// panel draws the playlist detail while it is open, or else the listing as the grid while it is
// on or the list, with the list and grid toggle in its top border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: the playback state, which marks the playing playlist or track, which tracks of the
//     detail are favorites, and the covers.
//   - drawn: the pickers and the covers of the grid's cards.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the listing's panel as drawn, whose menus hold the pickers.
//   - bool: true when the listing shows and false when the detail does.
func (s *State) panel(
	cv *canvas.Canvas, area *layout.Rect, frame *view.Frame, drawn *look, pal *style.Palette,
) (style.Panel, bool) {
	if s.detail != nil {
		s.detail.Draw(cv, area, frame, pal)

		return style.Panel{
			Title: "", Count: "", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
			CountCells: 0, Dashes: 0, Focused: false,
		}, false
	}

	playing, _ := frame.Playback.NowPlaying()

	var spec style.Panel

	if s.grid.On() {
		spec = drawGrid(cv, area, &playing, s, drawn, pal)
	} else {
		spec = drawList(cv, area, &playing, s, drawn, pal)
	}

	style.MarkToolbar(cv, area, &spec, []any{toggleZone{Grid: false}, toggleZone{Grid: true}})

	return spec, true
}

// drawList draws the Playlists panel with its visible playlists as a table.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - state: the view.
//   - look: the pickers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawList(
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	visible := area.Height - style.BorderCells - table.HeaderRows
	pos := state.playlists.Visible(visible)

	spec := grid.Panel(head(look, false), state.playlists, area.Width, pos.Offset, visible, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *catalog.Playlist) table.Row { return playlistRow(playlist, playing) }

	tbl := table.Table{
		Columns:   state.arrowed(columnsOf(&inside, countTitle(state.key, state.deps.Kinds))),
		Rows:      grid.Rows(state.playlists, pos.Offset, visible, build, ends(state), pal),
		MarkerCol: inside.Col,
		Cursor:    pos.Cursor - pos.Offset,
		Others:    table.MutedFrom,
		Title:     0,
	}

	table.Draw(cv, &inside, &tbl, pal)
	table.MarkRows(cv, &inside, &tbl, pos.Offset, func(index int) any { return rowZone{Index: index} })
	markColumns(cv, inside.Row, tbl.Columns, &state.order)
	scrollbar.Draw(cv, &scrollbar.Bar{
		ID: listBar{}, Track: table.Gutter(&inside), First: pos.Offset, Visible: visible,
		Total: state.playlists.Extent(), Focused: !pal.Blurred,
	}, pal)

	return spec
}

// drawGrid draws the Playlists panel with its playlists as a grid of cards, each with its title,
// its owner and its count with its noun.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - playing: the current item, or the zero item, which marks the playing playlist.
//   - state: the view.
//   - look: the pickers and the covers.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel as drawn.
func drawGrid(
	cv *canvas.Canvas, area *layout.Rect, playing *queue.Item, state *State, look *look, pal *style.Palette,
) style.Panel {
	first, count := state.grid.Span(area.Width, area.Height, state.playlists.Cursor(), state.playlists.Bound())
	spec := grid.Panel(head(look, true), state.playlists, area.Width, first, count, pal)
	inside := style.DrawPanel(cv, area, &spec, pal)
	build := func(playlist *catalog.Playlist) table.Row { return cardRow(playlist, playing, state.deps.Kinds) }

	grid.DrawCards(cv, area, &inside, &grid.Cards[catalog.Playlist]{
		Rows:   state.playlists,
		Cover:  look.cover,
		Tag:    func(index int) any { return cardZone{Index: index} },
		Shown:  grid.Rows(state.playlists, first, count, build, ends(state), pal),
		First:  first,
		Cursor: state.playlists.Cursor(),
	}, pal)

	return spec
}

// head returns what the Playlists panel's top border shows beside its count: Playlists and the
// pickers the caller built.
//
// Parameters:
//   - look: the pickers.
//   - gridOn: whether the grid shows.
//
// Returns:
//   - *grid.Head: the title, the room the count keeps, the pickers and the active button.
func head(look *look, gridOn bool) *grid.Head {
	return &grid.Head{Title: title, Menus: look.menus, CountCells: countCells, Grid: gridOn}
}

// ends returns the rows the view's listing shows where it has no playlist.
//
// They are the loading row, which includes the source's name, and the row of a listing that has
// none. The row that creates a playlist after the last of gofi's own is one too.
//
// Parameters:
//   - state: the view.
//
// Returns:
//   - *albumsview.Ends: the rows.
func ends(state *State) *grid.Ends {
	rows := grid.Ends{Last: nil, Loading: loadingCopy + state.source, Empty: noPlaylistsCopy}

	if state.creates {
		row := newPlaylistRow()

		rows.Last = &row
	}

	return &rows
}

// columnsOf lays out the columns of the playlists table across the inside of a panel.
//
// The playlist and its owner are placed as the Albums table lays out the album and the artist. The
// track or video count and the length are at the right edge, two cells apart. The length ends one
// cell before the border. The playlist takes half the width left of the length, up to
// [table.AlbumMaxWidth], and the owner follows it, up to [table.ArtistMaxWidth].
//
// Parameters:
//   - area: the inside of the panel.
//   - count: the title of the count column, Videos or Tracks.
//
// Returns:
//   - []table.Column: the columns, in the order of a row's cells.
func columnsOf(area *layout.Rect, count string) []table.Column {
	right := area.Col + area.Width - 1
	lengthCol := right - lengthWidth
	videosCol := lengthCol - table.LengthGap - videosWidth

	nameCol := area.Col + layout.Margin
	nameWidth := max(min((lengthCol-nameCol)/layout.Halves, table.AlbumMaxWidth), 0)
	ownerCol := nameCol + nameWidth + layout.Margin
	ownerWidth := max(min(videosCol-layout.Margin-ownerCol, table.ArtistMaxWidth), 0)

	return []table.Column{
		{Title: "Playlist", Col: nameCol, Width: nameWidth, AlignRight: false},
		{Title: "Owner", Col: ownerCol, Width: ownerWidth, AlignRight: false},
		{Title: count, Col: videosCol, Width: videosWidth, AlignRight: true},
		{Title: table.LengthTitle, Col: lengthCol, Width: lengthWidth, AlignRight: true},
	}
}

// playlistRow returns the table row of a loaded playlist, with its cells in the order of the
// playlists table's columns: the playlist, its owner, the track or video count and the length.
//
// An unknown count or length shows nothing. A playlist the user cannot change tags its title
// with its mark, such as read-only.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func playlistRow(playlist *catalog.Playlist, playing *queue.Item) table.Row {
	return table.Row{
		Cells: []string{
			playlist.Title, playlist.Owner, videosText(playlist.Count), format.Length(playlist.Duration),
		},
		Tag:      caption.PlaylistMark(playlist),
		Note:     nil,
		Playing:  playing.IsFrom(playlist.Origin()),
		Pending:  false,
		Favorite: false, Failed: false, Selected: false,
	}
}

// cardRow returns the row of a playlist's card in the grid: its title, its owner, and its count
// with its noun.
//
// The count reads as in 412 videos or 42 tracks, on the line an album's year takes. A playlist
// the user cannot change shows its mark there in place of the count, such as read-only.
//
// Parameters:
//   - playlist: the playlist's row.
//   - playing: the current item, or the zero item.
//   - kinds: declares which kinds of source play videos, or nil.
//
// Returns:
//   - table.Row: the row, marked when the current item plays from the playlist.
func cardRow(playlist *catalog.Playlist, playing *queue.Item, kinds accounts.Declarer) table.Row {
	last := caption.PlaylistMark(playlist)
	if last == "" {
		last = caption.PlaylistCount(playlist.Source, playlist.Count, kinds)
	}

	return table.Row{
		Cells:    []string{playlist.Title, playlist.Owner, last},
		Tag:      "",
		Note:     nil,
		Playing:  playing.IsFrom(playlist.Origin()),
		Pending:  false,
		Favorite: false, Failed: false, Selected: false,
	}
}

// countTitle returns the title of the count column of a source's playlists.
//
// Parameters:
//   - key: the key of the source.
//   - kinds: declares which kinds of source play videos, or nil.
//
// Returns:
//   - string: Videos for a source whose kind plays videos, such as YouTube, or Tracks.
func countTitle(key string, kinds accounts.Declarer) string {
	if accounts.DeclarationOf(key, kinds).PlaysVideos {
		return videosTitle
	}

	return tracksTitle
}

// videosText formats how many tracks or videos a playlist holds, such as 1,287, as the count
// column shows it.
//
// Parameters:
//   - count: the number of tracks or videos, or 0 or less when unknown.
//
// Returns:
//   - string: the count, or "" when it is unknown.
func videosText(count int) string {
	if count <= 0 {
		return ""
	}

	return format.Thousands(count)
}

// newPlaylistRow returns the row that ends the list of gofi's own playlists and creates one.
//
// The row shows in text-dim.
//
// Returns:
//   - table.Row: the row.
func newPlaylistRow() table.Row {
	return table.Row{
		Cells: []string{addto.NewPlaylistCopy}, Tag: "", Note: nil, Playing: false, Pending: true, Favorite: false,
		Failed: false, Selected: false,
	}
}
