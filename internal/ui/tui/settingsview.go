// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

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
	// pillGap is the blank cells between the Auto, Dark and Light choices.
	pillGap = 1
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
	// appearanceTitle names the Appearance section and its appearance choice.
	appearanceTitle = "Appearance"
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

// drawSettings draws the Settings panel: the sections at the left with the one under the list's
// cursor selected, a divider, and that section at the right: the Appearance section with the
// theme list and the appearance choice, or the lines of another section.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawSettings(cv *canvas.Canvas, area *layout.Rect, state *settingsState, pal *style.Palette) {
	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: settingsCopy, Count: "", Footer: "", Toolbar: nil, Menus: nil, Background: theme.Background,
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

	if state.section == sectionAppearance {
		drawAppearance(cv, &pane, state, pal)

		return
	}

	look := paneLook{cursor: -1, button: state.button}
	lines := state.lines()

	if stops := paneStops(lines); !state.listFocus && len(stops) > 0 {
		look.cursor = stops[state.stop()]
	}

	pane.Height = max(inside.Height-1, 0)
	drawPane(cv, &pane, lines, &look, pal)
}

// themeRows returns how many theme rows fit in a main panel: every theme, or as many as the
// panel leaves room for, at most themeListRows, and at least one.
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

// settingsSections returns the names of the settings sections, in display order.
//
// Returns:
//   - []string: the section names.
func settingsSections() []string {
	return []string{"Playback", "Library", appearanceTitle, "Sources", "Scrobbling", "Notifications", "Advanced"}
}

// drawSections draws the section list below a blank row, with the section under its cursor
// selected: an accent marker at the left edge on the alternate surface, as the boards show a
// selected section while the section's own controls have focus, or on the selection colors
// while the list has focus. A click on a section opens it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - inside: the inside of the panel.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawSections(cv *canvas.Canvas, inside *layout.Rect, state *settingsState, pal *style.Palette) {
	fill, bold := pal.Style(theme.Text, theme.SurfaceAlt, false), pal.Style(theme.Text, theme.SurfaceAlt, true)
	mark := pal.Style(theme.Accent, theme.SurfaceAlt, false)

	if state.listFocus {
		fill, bold, mark = pal.Cursor, pal.CursorBold, pal.Style(theme.Accent, theme.SelectionBg, false)
	}

	for i, name := range settingsSections() {
		row := inside.Row + 1 + i
		paint := pal.Muted

		if settingsSection(i) == state.section {
			cv.Fill(inside.Col, row, sectionsWidth, 1, fill)
			cv.Text(inside.Col, row, style.GlyphSelected, mark, 1)

			paint = bold
		}

		cv.Text(inside.Col+sectionNameInset, row, name, paint, sectionsWidth-sectionNameInset)
		cv.Mark(inside.Col, row, sectionsWidth, 1, settingsSectionZone{section: settingsSection(i)})
	}
}

// drawAppearance draws the Appearance section: its title, the Theme title with its New theme…,
// Import… and Export… buttons and the kept theme, the theme list between two rules, the preview
// hint, and the appearance choice.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: where the section goes.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawAppearance(cv *canvas.Canvas, pane *layout.Rect, state *settingsState, pal *style.Palette) {
	end := pane.Col + pane.Width

	cv.Text(pane.Col, pane.Row, appearanceTitle, pal.Title, pane.Width)

	keptName := ""
	if row := state.rowOf(state.kept); row >= 0 {
		keptName = state.choices[row].theme.Name + style.MenuArrow
	}

	titleRow := pane.Row + themeTitleRow
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)

	cv.Text(pane.Col, titleRow, themeTitle, pal.Text, pane.Width)

	cols := drawRightAligned(cv, end, titleRow, buttonGap, []style.Segment{
		{Style: button, Text: themeNewCopy},
		{Style: button, Text: themeImportCopy},
		{Style: button, Text: themeExportCopy},
		{Style: pal.AccentBold, Text: keptName},
	})
	cv.Mark(cols[0], titleRow, canvas.Width(themeNewCopy), 1, themeNewZone{})
	cv.Mark(cols[1], titleRow, canvas.Width(themeImportCopy), 1, themeImportZone{})
	cv.Mark(cols[2], titleRow, canvas.Width(themeExportCopy), 1, themeExportZone{})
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

// drawAppearanceChoice draws the appearance choice: its title at the left and Auto, Dark and Light at the
// right, the chosen one on the accent. While the choice has focus, its row takes the selection
// colors. A click on a choice previews its appearance.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: where the row goes.
//   - state: the Settings view.
//   - pal: the styles to draw with.
func drawAppearanceChoice(cv *canvas.Canvas, line *layout.Rect, state *settingsState, pal *style.Palette) {
	title := pal.Text
	if state.focus == focusAppearance && !state.listFocus {
		cv.Fill(line.Col, line.Row, line.Width, 1, pal.Cursor)

		title = pal.CursorBold
	}

	cv.Text(line.Col, line.Row, appearanceTitle, title, line.Width)

	modes := appearanceModes()
	pills := make([]style.Segment, 0, len(modes))

	for _, mode := range modes {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == state.pick.mode {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + appearanceLabel(mode) + " "})
	}

	cols := drawRightAligned(cv, line.Col+line.Width, line.Row, pillGap, pills)

	for i, mode := range modes {
		cv.Mark(cols[i], line.Row, canvas.Width(pills[i].Text), 1, appearanceZone{mode: mode})
	}
}

// appearanceLabel returns how the appearance choice names a ui.appearance value.
//
// Parameters:
//   - mode: the ui.appearance value.
//
// Returns:
//   - string: Auto, Dark or Light.
func appearanceLabel(mode string) string {
	switch mode {
	case appearanceDark:
		return "Dark"
	case appearanceLight:
		return "Light"
	default:
		return "Auto"
	}
}

// drawRightAligned draws segments in a row that ends before a column, with gap blank cells
// between them. The cells of the gaps keep the row's styles.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last segment.
//   - row: the row.
//   - gap: the blank cells between two segments.
//   - segments: the segments, from left to right.
//
// Returns:
//   - []int: the first column of each segment.
func drawRightAligned(cv *canvas.Canvas, end, row, gap int, segments []style.Segment) []int {
	width := gap * (len(segments) - 1)
	for _, seg := range segments {
		width += canvas.Width(seg.Text)
	}

	col := end - width
	cols := make([]int, 0, len(segments))

	for _, seg := range segments {
		cols = append(cols, col)

		col += cv.Text(col, row, seg.Text, seg.Style, -1) + gap
	}

	return cols
}
