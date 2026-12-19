// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sidebar

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Values is what the full layout's sidebar lists: the views, gofi's built-in lists, the sources and
// Settings, and which of them are selected or under the cursor.
type Values struct {
	// OpenList is the Ref of the built-in list whose detail shows, which selects its row in place
	// of the Playlists view's, or "".
	OpenList string
	// Views are the views, in the order of their numbers. The SOURCES header stands for one.
	Views []View
	// Lists are gofi's built-in lists, which follow the views above the SOURCES header, or nil
	// while gofi keeps no playlists.
	Lists []List
	// Sources are the sources, local files first.
	Sources []Source
	// Cursor is the place of the row under the cursor among the rows [Values.Targets] returns,
	// or -1 while the sidebar has no focus.
	Cursor int
	// Open is the number of the view that shows, or 0 while none is selected.
	Open int
	// Active is the place of the selected source, or -1 while none is.
	Active int
	// Settings reports whether the Settings view shows, which selects its row.
	Settings bool
	// Empty reports whether the first run shows before any server was added, so none yet stands
	// in the sources' place.
	Empty bool
}

// ViewZone is a view's row of the sidebar or the SOURCES header, which a click opens the view of.
type ViewZone struct {
	// Number is the view's number, the key that opens it.
	Number int
}

// SourceZone is a source of the sidebar, which a click lists on the Playlists view or as the
// active source.
type SourceZone struct {
	// Index is the source's position in display order.
	Index int
}

// AddSourceZone asks to add a source: the sidebar's Add source row and the Sources view's
// button.
type AddSourceZone struct{}

// SettingsZone opens and closes the Settings view, from the sidebar's last row.
type SettingsZone struct{}

// Sidebar layout and copy, from the full layout boards.
const (
	// noSourcesCopy stands in the sidebar for the sources while the first run shows none.
	noSourcesCopy = "none yet"
	// glyphSettings marks the settings row.
	glyphSettings = "⚙"
	// sourcesGap is the blank rows between the views and the SOURCES header.
	sourcesGap = 1
	// sidebarEnds is how many rows the sidebar's cursor stops on after the sources: the add source
	// row and Settings.
	sidebarEnds = 2
)

// Targets returns the rows of the sidebar its cursor stops on, from the top, as the zones a click
// on each row hits: the views, the built-in lists and the SOURCES header, the sources and the add
// source row as far as the window's height leaves room above Settings, and Settings.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - []any: the rows' zones.
func (s *Values) Targets(height int) []any {
	room := s.room(layout.PanelHeight(height) - style.BorderCells)
	shown := min(len(s.Sources), max(room, 0))
	targets := make([]any, 0, len(s.Views)+len(s.Lists)+shown+sidebarEnds)

	for i := range s.Views {
		if s.Views[i].Header {
			for j := range s.Lists {
				targets = append(targets, ListZone{Ref: s.Lists[j].Ref})
			}
		}

		targets = append(targets, ViewZone{Number: s.Views[i].Number})
	}

	for i := range shown {
		targets = append(targets, SourceZone{Index: i})
	}

	if room > shown {
		targets = append(targets, AddSourceZone{})
	}

	return append(targets, SettingsZone{})
}

// cursorTag returns the zone of the row under the cursor in a window of a height.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - any: the zone, or nil while the sidebar has no focus.
func (s *Values) cursorTag(height int) any {
	if s.Cursor < 0 {
		return nil
	}

	targets := s.Targets(height)

	return targets[min(s.Cursor, len(targets)-1)]
}

// look returns how a row of the sidebar shows: selected for the view that shows, the selected
// source and Settings while its view shows, under the cursor for the row the cursor is on, and
// plain otherwise.
//
// Parameters:
//   - zone: the row's zone.
//   - cursor: the zone of the row under the cursor, or nil.
//
// Returns:
//   - rowLook: how the row shows.
func (s *Values) look(zone, cursor any) rowLook {
	selected := false

	switch row := zone.(type) {
	case ViewZone:
		selected = row.Number == s.Open && s.OpenList == ""
	case ListZone:
		selected = row.Ref == s.OpenList
	case SourceZone:
		selected = row.Index == s.Active
	case SettingsZone:
		selected = s.Settings
	default:
		// The add source row is never selected.
	}

	switch {
	case selected:
		return selectedRow
	case zone == cursor:
		return cursorRow
	default:
		return plainRow
	}
}

// room returns how many rows of the sidebar the sources and the add source row may take: its rows
// inside the border less the views, the built-in lists, the gap above the SOURCES header and
// Settings.
//
// Parameters:
//   - inside: the sidebar's height inside its border.
//
// Returns:
//   - int: the rows.
func (s *Values) room(inside int) int {
	return inside - len(s.Views) - len(s.Lists) - sourcesGap - 1
}

// Draw draws the sidebar below the header, as tall as the main panel.
//
// It draws the views with their icons and keys and gofi's built-in lists, then the sources with
// their status and their count of what the open view counts, and Settings on the last row. The
// open view or the built-in list whose detail shows, the selected source and Settings while its
// view shows are selected. Sources that do not fit above Settings are left out. While the sidebar
// has focus, its border takes the focus colors. The row under its cursor takes the selection
// colors without the marker, unless the row is selected. A click on a view's row or the SOURCES
// header opens the view. A click on a built-in list opens its detail. A click on a source lists it
// on the Playlists view or as the active source. A click on Settings opens the Settings view.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - side: what the sidebar lists.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, side *Values, pal *style.Palette) {
	area := layout.Rect{
		Col: 0, Row: layout.FullTop, Width: layout.SidebarWidth, Height: layout.PanelHeight(cv.Height()),
	}
	inside := style.DrawPanel(cv, &area, &style.Panel{
		Title: caption.LibraryLabel, Count: "", Picked: "", Footer: "", Toolbar: nil, Menus: nil,
		Background: theme.Surface, CountCells: 0, Dashes: 0, Focused: side.Cursor >= 0,
	}, pal)
	surface := style.On(pal.Theme, theme.Surface)
	cursor := side.cursorTag(cv.Height())
	row := inside.Row

	for i := range side.Views {
		view := &side.Views[i]
		if view.Header {
			row = drawLists(cv, &inside, row, side, cursor, pal) + sourcesGap
		}

		zone := ViewZone{Number: view.Number}

		drawRow(cv, &inside, row, view.item(&surface), side.look(zone, cursor), pal)
		cv.MarkHover(inside.Col, row, inside.Width, 1, zone)

		row++
	}

	settings := inside.Row + inside.Height - 1
	rows := layout.Rect{Col: inside.Col, Row: row, Width: inside.Width, Height: settings - row}
	drawSources(cv, &inside, &rows, side, cursor, pal)

	gear := item{
		icon: glyphSettings, name: caption.SettingsLabel, note: "", label: "", iconStyle: surface.Muted,
		nameStyle: surface.Text, noteStyle: surface.Dim, labelStyle: surface.Dim,
	}

	drawRow(cv, &inside, settings, &gear, side.look(SettingsZone{}, cursor), pal)
	cv.MarkHover(inside.Col, settings, inside.Width, 1, SettingsZone{})
}

// drawLists draws the built-in lists from a row down, each a row that a click opens the detail
// of.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the row of the first list.
//   - side: what the sidebar lists.
//   - cursor: the zone of the row under the sidebar's cursor, or nil.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the row after the last list.
func drawLists(cv *canvas.Canvas, inside *layout.Rect, row int, side *Values, cursor any, pal *style.Palette) int {
	surface := style.On(pal.Theme, theme.Surface)

	for i := range side.Lists {
		zone := ListZone{Ref: side.Lists[i].Ref}

		drawRow(cv, inside, row, side.Lists[i].item(&surface), side.look(zone, cursor), pal)
		cv.MarkHover(inside.Col, row, inside.Width, 1, zone)

		row++
	}

	return row
}

// drawSources draws the sources from the top of rows down, as far as rows reaches. The selected
// source is selected. The row that adds a source comes last. The row under the sidebar's cursor
// takes the selection colors. A click on a source lists it on the Playlists view or as the active
// source. A click on the last row asks to add a source. While the first run shows before any
// server was added, the music folders it is picking are no source yet. Then "none yet" stands in
// their row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - rows: the rows the sources may take.
//   - side: what the sidebar lists.
//   - cursor: the zone of the row under the sidebar's cursor, or nil.
//   - pal: the styles to draw with.
func drawSources(cv *canvas.Canvas, inside, rows *layout.Rect, side *Values, cursor any, pal *style.Palette) {
	surface := style.On(pal.Theme, theme.Surface)
	row, end := rows.Row, rows.Row+rows.Height
	sources := side.Sources

	if side.Empty {
		if row < end {
			col := inside.Col + sidebarNameInset
			cv.Text(col, row, noSourcesCopy, surface.Dim, inside.Col+inside.Width-col)

			row++
		}

		sources = nil
	}

	for i := range sources {
		if row >= end {
			return
		}

		zone := SourceZone{Index: i}

		drawRow(cv, inside, row, sources[i].item(&surface), side.look(zone, cursor), pal)
		cv.MarkHover(inside.Col, row, inside.Width, 1, zone)

		row++
	}

	if row < end {
		dim := pal.Style(theme.TextDim, theme.Surface, false)
		add := item{
			icon: style.GlyphAdd, name: caption.AddSourceLabel, note: "", label: "", iconStyle: dim,
			nameStyle: dim, noteStyle: dim, labelStyle: dim,
		}

		drawRow(cv, inside, row, &add, side.look(AddSourceZone{}, cursor), pal)
		cv.MarkHover(inside.Col, row, inside.Width, 1, AddSourceZone{})
	}
}
