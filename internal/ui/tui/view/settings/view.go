// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Look is what the caller adds to the Settings panel.
type Look struct {
	// Zones are the tags of the buttons whose clicks the caller handles.
	Zones *Zones
}

// Zones are the tags of the Appearance section's buttons that open a dialog, which the caller
// handles clicks on.
type Zones struct {
	// NewTheme tags New theme…, which opens the theme editor with a copy of the theme under the
	// cursor.
	NewTheme any
	// ImportTheme tags Import…, which opens the Import theme dialog.
	ImportTheme any
}

// Title names the Settings view, in its panel's border.
const Title = "Settings"

// Settings panel layout, from the 120x36 settings board.
const (
	// sectionsWidth is the width of the section list, which the selected section's highlight
	// fills.
	sectionsWidth = 18
	// sectionNameInset is how far the section names start from the inside of the border.
	sectionNameInset = 2
	// paneGap is the blank cells between the divider and the Appearance section, and between
	// the section and the border.
	paneGap = 1
	// buttonGap is the blank cells between the buttons and the theme picker of the Theme row.
	buttonGap = 2
	// themeTitleRow is the row of the Theme title and its buttons, below the section title.
	themeTitleRow = 2
	// themeListTop is the row of the first theme, below the section title.
	themeListTop = 6
	// appearanceRows is how many rows the section takes besides the theme list: six above it,
	// five below it, and a blank row at the bottom of the panel.
	appearanceRows = 12
	// themeListRows is the most theme rows the list shows, as the Settings › Appearance boards
	// show nine at 120x36 and scroll to a tenth.
	themeListRows = 9
)

// Rows below the theme list, counted from the row after the last theme.
const (
	// previewGap is the row of the preview hint.
	previewGap = 1
	// choiceGap is the row of the Auto, Dark and Light choice.
	choiceGap = 3
)

// Settings panel copy, from the 120x36 settings board.
const (
	// themeTitle names the theme list.
	themeTitle = "Theme"
	// themeNewCopy is the button that opens the theme editor with a copy of a theme.
	themeNewCopy = " New theme… "
	// themeImportCopy is the button that imports a theme.
	themeImportCopy = " Import… "
	// themeExportCopy is the button that exports a theme.
	themeExportCopy = " Export… "
	// themeNote follows the Theme title, in the board's spelling.
	//nolint:misspell // The locked board spells it so.
	themeNote = "Colours for every view. Import Ghostty, base16/base24 or gofi themes."
	// previewHint follows the theme list.
	previewHint = "Preview applies instantly · enter keep · esc revert"
	// appearanceNote follows the appearance choice.
	appearanceNote = "Auto follows your terminal background."
)

// Draw draws the Settings panel. The sections are at the left, with the one under the list's
// cursor selected. A divider follows, and that section is at the right. It is the Appearance
// section with the theme list and the appearance choice, or the lines of another section.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the Settings view.
//   - look: the tags of the buttons whose clicks the caller handles.
//   - pal: the styles to draw with.
func Draw(cv *canvas.Canvas, area *layout.Rect, state *State, look *Look, pal *style.Palette) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: Title, Count: "", Footer: "", Toolbar: nil, Menus: nil, Background: theme.Background,
		CountCells: 0, Dashes: 0, Focused: true,
	}, pal)

	drawSections(cv, &inside, state, pal)

	divider := inside.Col + sectionsWidth
	for row := inside.Row; row < inside.Row+inside.Height-1; row++ {
		cv.Text(divider, row, style.EdgeVertical, pal.Border, 1)
	}

	paneCol := divider + 1 + paneGap
	paneEnd := inside.Col + inside.Width - paneGap
	pane := layout.Rect{Col: paneCol, Row: inside.Row, Width: paneEnd - paneCol, Height: inside.Height}

	if state.section == SectionAppearance {
		drawAppearance(cv, &pane, state, look.Zones, pal)

		return
	}

	spot := paneLook{cursor: -1, button: state.button}
	lines := state.lines()

	if stops := paneStops(lines); !state.listFocus && len(stops) > 0 {
		spot.cursor = stops[state.stop()]
	}

	pane.Height = max(inside.Height-1, 0)
	drawPane(cv, &pane, lines, &spot, pal)
}

// themeRows returns how many theme rows fit in a main panel. That is every theme, or as many as
// the panel leaves room for. It is at most 9 and at least one.
//
// Parameters:
//   - height: the height of the main panel, border included.
//   - count: the number of themes.
//
// Returns:
//   - int: the number of visible theme rows.
func themeRows(height, count int) int {
	return max(min(count, height-style.BorderCells-appearanceRows, themeListRows), 1)
}

// sectionNames returns the names of the settings sections, in display order.
//
// Returns:
//   - []string: the section names.
func sectionNames() []string {
	return []string{"Playback", "Library", form.AppearanceCopy, "Sources", "Scrobbling", "Desktop", "Advanced"}
}

// drawSections draws the section list below a blank row, with the section under its cursor
// selected. The selected section has an accent marker at the left edge. It sits on the alternate
// surface while the section's own controls have focus, as the boards show a selected section. It
// sits on the selection colors while the list has focus. A click on a section opens it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawSections(cv *canvas.Canvas, inside *layout.Rect, state *State, pal *style.Palette) {
	fill, bold := pal.Style(theme.Text, theme.SurfaceAlt, false), pal.Style(theme.Text, theme.SurfaceAlt, true)
	mark := pal.Style(theme.Accent, theme.SurfaceAlt, false)

	if state.listFocus {
		fill, bold, mark = pal.Cursor, pal.CursorBold, pal.Style(theme.Accent, theme.SelectionBg, false)
	}

	for i, name := range sectionNames() {
		row := inside.Row + 1 + i
		paint := pal.Muted

		if Section(i) == state.section {
			cv.Fill(inside.Col, row, sectionsWidth, 1, fill)
			cv.Text(inside.Col, row, style.GlyphSelected, mark, 1)

			paint = bold
		}

		cv.Text(inside.Col+sectionNameInset, row, name, paint, sectionsWidth-sectionNameInset)
		cv.Mark(inside.Col, row, sectionsWidth, 1, SectionZone{Section: Section(i)})
	}
}

// drawAppearance draws the Appearance section. Its title comes first, then the Theme title with
// its New theme…, Import… and Export… buttons and the kept theme. The theme list follows between
// two rules, then the preview hint and the appearance choice.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: where the section goes.
//   - state: the Settings view.
//   - zones: the tags of the New theme… and Import… buttons.
//   - pal: the styles to draw with.
func drawAppearance(cv *canvas.Canvas, pane *layout.Rect, state *State, zones *Zones, pal *style.Palette) {
	end := pane.Col + pane.Width

	cv.Text(pane.Col, pane.Row, form.AppearanceCopy, pal.Title, pane.Width)

	keptName := ""
	if row := state.rowOf(state.kept); row >= 0 {
		keptName = state.choices[row].theme.Name + style.MenuArrow
	}

	titleRow := pane.Row + themeTitleRow
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)

	cv.Text(pane.Col, titleRow, themeTitle, pal.Text, pane.Width)

	cols := style.DrawRightAligned(cv, end, titleRow, buttonGap, []style.Segment{
		{Style: button, Text: themeNewCopy},
		{Style: button, Text: themeImportCopy},
		{Style: button, Text: themeExportCopy},
		{Style: pal.AccentBold, Text: keptName},
	})
	cv.Mark(cols[0], titleRow, canvas.Width(themeNewCopy), 1, zones.NewTheme)
	cv.Mark(cols[1], titleRow, canvas.Width(themeImportCopy), 1, zones.ImportTheme)
	cv.Mark(cols[2], titleRow, canvas.Width(themeExportCopy), 1, ExportZone{})
	cv.Text(pane.Col, titleRow+1, canvas.Fit(themeNote, pane.Width), pal.Dim, -1)

	listTop := pane.Row + themeListTop
	visible := max(min(len(state.choices), pane.Height-appearanceRows, themeListRows), 0)
	below := listTop + visible

	style.DrawRule(cv, pane.Col, listTop-1, pane.Width, pal.Border)
	drawThemeList(cv, &layout.Rect{Col: pane.Col, Row: listTop, Width: pane.Width, Height: visible}, state, pal)
	style.DrawRule(cv, pane.Col, below, pane.Width, pal.Border)
	cv.Text(pane.Col, below+previewGap, canvas.Fit(previewHint, pane.Width), pal.Dim, -1)

	choice := layout.Rect{Col: pane.Col, Row: below + choiceGap, Width: pane.Width, Height: 1}
	drawAppearanceChoice(cv, &choice, state, pal)
	cv.Text(pane.Col, below+choiceGap+1, canvas.Fit(appearanceNote, pane.Width), pal.Dim, -1)
}

// drawAppearanceChoice draws the appearance choice: its title at the left and Auto, Dark and Light
// at the right. The chosen one is on the accent. While the choice has focus, its row takes the
// selection colors. A click on a choice previews its appearance.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: where the row goes.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawAppearanceChoice(cv *canvas.Canvas, line *layout.Rect, state *State, pal *style.Palette) {
	title := pal.Text
	if state.focus == focusAppearance && !state.listFocus {
		cv.Fill(line.Col, line.Row, line.Width, 1, pal.Cursor)

		title = pal.CursorBold
	}

	cv.Text(line.Col, line.Row, form.AppearanceCopy, title, line.Width)

	modes := theme.Modes()
	pills := make([]style.Segment, 0, len(modes))

	for _, mode := range modes {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == state.pick.Mode {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + form.AppearanceLabel(mode) + " "})
	}

	cols := style.DrawRightAligned(cv, line.Col+line.Width, line.Row, style.PillGap, pills)

	for i, mode := range modes {
		cv.Mark(cols[i], line.Row, canvas.Width(pills[i].Text), 1, AppearanceZone{Mode: mode})
	}
}
