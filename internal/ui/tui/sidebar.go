// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// sidebarItem is one row of the sidebar as it is drawn: its texts and their styles.
type sidebarItem struct {
	// icon is the glyph before the name, such as a view's icon or a source's status mark.
	icon string
	// name is the name of the view or the source.
	name string
	// note follows the name, such as the length of the queue, or is "".
	note string
	// label sits at the right, such as a view's key or a source's count, or is "".
	label string
	// iconStyle is the style of the icon.
	iconStyle canvas.Style
	// nameStyle is the style of the name.
	nameStyle canvas.Style
	// noteStyle is the style of the note.
	noteStyle canvas.Style
	// labelStyle is the style of the label.
	labelStyle canvas.Style
}

// Sidebar layout and copy, from the full layout boards.
const (
	// sidebarTitle is the name in the sidebar's top border.
	sidebarTitle = "Library"
	// noSourcesCopy stands in the sidebar for the sources while the first run shows none.
	noSourcesCopy = "none yet"
	// sourcesHeader heads the list of sources.
	sourcesHeader = "SOURCES"
	// glyphSettings marks the settings row.
	glyphSettings = "⚙"
	// sidebarIconInset is how far the icons start from the inside of the sidebar's border.
	sidebarIconInset = 2
	// sidebarNameInset is how far the names start from the inside of the sidebar's border.
	sidebarNameInset = 4
	// sidebarEndInset is how far the labels end from the inside of the sidebar's right border.
	sidebarEndInset = 1
	// sourcesGap is the blank rows between the views and the SOURCES header.
	sourcesGap = 1
)

// drawSidebar draws the sidebar. It draws the Library views with their icons and keys. It draws the
// sources with their status and their count of what the open view counts. Settings goes on the last
// row. The open view and the source it lists are selected. While the Playlists view is open, that
// source is the view's own, which is none for gofi's own playlists. Otherwise it is the active
// source. No view is selected while the Search or the Now playing view shows in the open view's
// place. Settings is selected while the Settings view shows. The SOURCES header is selected while
// the Sources view is open. Sources that do not fit above Settings are left out. While the sidebar
// has focus, its border takes the focus colors. The row under its cursor takes the selection colors
// without the marker, unless the row is selected. A click on a view's row or the SOURCES header
// opens the view. A click on a source lists it on the Playlists view or as the active source. A
// click on Settings opens the Settings view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the sidebar goes, including its border.
//   - st: the playback state, whose queue length the Queue view shows.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawSidebar(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: sidebarTitle, Count: "", Footer: "", Toolbar: nil, Menus: nil, Background: theme.Surface,
		CountCells: 0, Dashes: 0, Focused: vw.focus == focusSidebar,
	}, pal)
	surface := style.On(pal.Theme, theme.Surface)
	cursor := sidebarCursor(vw, sidebarRoom(inside.Height))
	open := vw.tab

	if tabHidden(vw) {
		open = 0
	}

	row := inside.Row

	for _, each := range tabs() {
		if each == tabSources {
			row += sourcesGap
		}

		spec := vw.spec(each)
		item := viewItem(&spec, st, &surface)

		switch {
		case each == open:
			item = selectRow(cv, &inside, row, &item, pal)
		case cursor == chrome.TabZone{Number: int(each)}:
			item = cursorRow(cv, &inside, row, &item, pal)
		default:
			// Other rows keep their look.
		}

		drawSidebarItem(cv, &inside, row, &item)
		cv.Mark(inside.Col, row, inside.Width, 1, chrome.TabZone{Number: int(each)})

		row++
	}

	settings := inside.Row + inside.Height - 1
	rows := layout.Rect{Col: inside.Col, Row: row, Width: inside.Width, Height: settings - row}
	drawSources(cv, &inside, &rows, vw, cursor, pal)

	gear := sidebarItem{
		icon: glyphSettings, name: settingsview.Title, note: "", label: "", iconStyle: surface.Muted,
		nameStyle: surface.Text, noteStyle: surface.Dim, labelStyle: surface.Dim,
	}

	switch {
	case vw.settings != nil:
		gear = selectRow(cv, &inside, settings, &gear, pal)
	case cursor == chrome.SettingsZone{}:
		gear = cursorRow(cv, &inside, settings, &gear, pal)
	default:
		// Settings keeps its look.
	}

	drawSidebarItem(cv, &inside, settings, &gear)
	cv.Mark(inside.Col, settings, inside.Width, 1, chrome.SettingsZone{})
}

// drawSources draws the sources from the top of rows down, as far as rows reaches. The source the
// open view lists is selected. The row that adds a source comes last. The row under the sidebar's
// cursor takes the selection colors. A click on a source lists it on the Playlists view or as the
// active source. A click on the last row asks to add a source. While the first run shows and no
// server was added, the music folders it is picking are no source yet. Then none yet stands in
// their row.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - rows: the rows the sources may take.
//   - vw: the TUI state, which holds the sources and the active one.
//   - cursor: the zone tag of the row under the sidebar's cursor, or nil.
//   - pal: the styles to draw with.
func drawSources(cv *canvas.Canvas, inside, rows *layout.Rect, vw *view, cursor any, pal *style.Palette) {
	surface := style.On(pal.Theme, theme.Surface)
	row, end := rows.Row, rows.Row+rows.Height
	lineup := vw.lineup

	if vw.welcome != nil && len(lineup) <= 1 {
		if row < end {
			col := inside.Col + sidebarNameInset
			cv.Text(col, row, noSourcesCopy, surface.Dim, inside.Col+inside.Width-col)

			row++
		}

		lineup = nil
	}

	for i := range lineup {
		if row >= end {
			return
		}

		look := sourcecard.Listed(vw.lineup[i].Status)
		label, tone := sourcecard.Label(&look, vw.lineup[i].Count, vw.lineup[i].Counted)
		item := sidebarItem{
			icon: look.Mark, name: vw.lineup[i].Name, note: "", label: label,
			iconStyle: surface.Style(look.Tone, theme.Surface, false), nameStyle: surface.Text,
			noteStyle: surface.Dim, labelStyle: surface.Style(tone, theme.Surface, false),
		}

		switch {
		case i == vw.active:
			item = selectRow(cv, inside, row, &item, pal)
		case cursor == chrome.SourceZone{Index: i}:
			item = cursorRow(cv, inside, row, &item, pal)
		default:
			// Other sources keep their look.
		}

		drawSidebarItem(cv, inside, row, &item)
		cv.Mark(inside.Col, row, inside.Width, 1, chrome.SourceZone{Index: i})

		row++
	}

	if row < end {
		drawAddRow(cv, inside, row, cursor, pal)
	}
}

// drawAddRow draws the sidebar's add source row, dim, or in the selection colors under the
// sidebar's cursor. A click on it asks to add a source.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the canvas row.
//   - cursor: the zone tag of the row under the sidebar's cursor, or nil.
//   - pal: the styles to draw with.
func drawAddRow(cv *canvas.Canvas, inside *layout.Rect, row int, cursor any, pal *style.Palette) {
	dim := pal.Style(theme.TextDim, theme.Surface, false)
	add := sidebarItem{
		icon: style.GlyphAdd, name: signin.AddSourceCopy, note: "", label: "", iconStyle: dim, nameStyle: dim,
		noteStyle: dim, labelStyle: dim,
	}

	if cursor == (chrome.AddSourceZone{}) {
		add = cursorRow(cv, inside, row, &add, pal)
	}

	drawSidebarItem(cv, inside, row, &add)
	cv.Mark(inside.Col, row, inside.Width, 1, chrome.AddSourceZone{})
}

// selectRow paints a row of the sidebar selected: the selection colors across the inside of the
// sidebar, with the accent marker at its left edge.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the canvas row.
//   - item: the row's texts and styles.
//   - pal: the styles to draw with.
//
// Returns:
//   - sidebarItem: the row with every text in the selection colors and the name in bold.
func selectRow(cv *canvas.Canvas, inside *layout.Rect, row int, item *sidebarItem, pal *style.Palette) sidebarItem {
	shown := cursorRow(cv, inside, row, item, pal)

	cv.Text(inside.Col, row, style.GlyphSelected, pal.Style(theme.Accent, theme.SelectionBg, false), 1)

	return shown
}

// cursorRow paints the row under the sidebar's cursor: the selection colors across the inside of
// the sidebar, as the lists draw their cursor row, with no marker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the canvas row.
//   - item: the row's texts and styles.
//   - pal: the styles to draw with.
//
// Returns:
//   - sidebarItem: the row with every text in the selection colors and the name in bold.
func cursorRow(cv *canvas.Canvas, inside *layout.Rect, row int, item *sidebarItem, pal *style.Palette) sidebarItem {
	plain := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	cv.Fill(inside.Col, row, inside.Width, 1, plain)

	shown := *item

	shown.iconStyle, shown.noteStyle, shown.labelStyle = plain, plain, plain
	shown.nameStyle = pal.Style(theme.SelectionFg, theme.SelectionBg, true)

	return shown
}

// drawSidebarItem draws one row of the sidebar: the icon, the name and its note, and the label
// at the right. A row without an icon, such as the SOURCES header, starts its name where the
// icons do. A name too long for the row is cut short, and its note is left out when it does not
// fit.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the sidebar.
//   - row: the canvas row.
//   - item: the row's texts and styles.
func drawSidebarItem(cv *canvas.Canvas, inside *layout.Rect, row int, item *sidebarItem) {
	iconCol := inside.Col + sidebarIconInset
	end := inside.Col + inside.Width - sidebarEndInset
	labelCol := end - canvas.Width(item.label)

	nameCol := iconCol
	if item.icon != "" {
		nameCol = inside.Col + sidebarNameInset

		cv.Text(iconCol, row, item.icon, item.iconStyle, 1)
	}

	nameEnd := end
	if item.label != "" {
		nameEnd = labelCol - menu.LabelGap
	}

	col := nameCol + cv.Text(nameCol, row, canvas.Fit(item.name, nameEnd-nameCol), item.nameStyle, -1)

	if note := " " + item.note; item.note != "" && col+canvas.Width(note) <= nameEnd {
		cv.Text(col, row, note, item.noteStyle, -1)
	}

	cv.Text(labelCol, row, item.label, item.labelStyle, -1)
}

// viewItem returns how a view shows in the sidebar. A Library view shows its icon, its name and its
// key, with the length of the queue for the Queue view. The Sources view shows as the SOURCES
// header with its key.
//
// Parameters:
//   - spec: the view's tab.
//   - st: the playback state, whose queue length the Queue view shows.
//   - pal: the styles on the sidebar's surface.
//
// Returns:
//   - sidebarItem: the row.
func viewItem(spec *tabSpec, st *playback.State, pal *style.Palette) sidebarItem {
	each := spec.kind
	if each == tabSources {
		return sidebarItem{
			icon: "", name: sourcesHeader, note: "", label: each.key(), iconStyle: pal.Dim, nameStyle: pal.DimBold,
			noteStyle: pal.Dim, labelStyle: pal.Dim,
		}
	}

	note := ""
	if each == tabQueue && len(st.Queue) > 0 {
		note = strconv.Itoa(len(st.Queue))
	}

	return sidebarItem{
		icon: spec.icon, name: spec.title, note: note, label: each.key(), iconStyle: pal.Muted,
		nameStyle: pal.Text, noteStyle: pal.Dim, labelStyle: pal.Dim,
	}
}
