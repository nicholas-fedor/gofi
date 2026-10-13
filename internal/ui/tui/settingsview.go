// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
func drawSettings(cv *canvas.Canvas, area *rect, state *settingsState, pal *palette) {
	inside := drawPanel(cv, area, &panelSpec{
		title: settingsCopy, count: "", footer: "", toolbar: nil, menus: nil, background: theme.Background,
		countCells: 0, dashes: 0, focused: true,
	}, pal)

	drawSections(cv, &inside, state, pal)

	divider := inside.col + sectionsWidth
	for row := inside.row; row < inside.row+inside.height-1; row++ {
		cv.Text(divider, row, edgeVertical, pal.border, 1)
	}

	paneCol := divider + 1 + paneGap
	paneEnd := inside.col + inside.width - paneGap
	pane := rect{col: paneCol, row: inside.row, width: paneEnd - paneCol, height: inside.height}

	if state.section == sectionAppearance {
		drawAppearance(cv, &pane, state, pal)

		return
	}

	look := paneLook{cursor: -1, button: state.button}
	lines := state.lines()

	if stops := paneStops(lines); !state.listFocus && len(stops) > 0 {
		look.cursor = stops[state.stop()]
	}

	pane.height = max(inside.height-1, 0)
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
	return max(min(count, height-borderCells-appearanceRows, themeListRows), 1)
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
func drawSections(cv *canvas.Canvas, inside *rect, state *settingsState, pal *palette) {
	fill, bold := pal.style(theme.Text, theme.SurfaceAlt, false), pal.style(theme.Text, theme.SurfaceAlt, true)
	mark := pal.style(theme.Accent, theme.SurfaceAlt, false)

	if state.listFocus {
		fill, bold, mark = pal.cursor, pal.cursorBold, pal.style(theme.Accent, theme.SelectionBg, false)
	}

	for i, name := range settingsSections() {
		row := inside.row + 1 + i
		style := pal.muted

		if settingsSection(i) == state.section {
			cv.Fill(inside.col, row, sectionsWidth, 1, fill)
			cv.Text(inside.col, row, glyphSelected, mark, 1)

			style = bold
		}

		cv.Text(inside.col+sectionNameInset, row, name, style, sectionsWidth-sectionNameInset)
		cv.Mark(inside.col, row, sectionsWidth, 1, settingsSectionZone{section: settingsSection(i)})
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
func drawAppearance(cv *canvas.Canvas, pane *rect, state *settingsState, pal *palette) {
	end := pane.col + pane.width

	cv.Text(pane.col, pane.row, appearanceTitle, pal.title, pane.width)

	keptName := ""
	if row := state.rowOf(state.kept); row >= 0 {
		keptName = state.choices[row].theme.Name + menuArrow
	}

	titleRow := pane.row + themeTitleRow
	button := pal.style(theme.Text, theme.SurfaceAlt, false)

	cv.Text(pane.col, titleRow, themeTitle, pal.text, pane.width)

	cols := drawRightAligned(cv, end, titleRow, buttonGap, []segment{
		{style: button, text: themeNewCopy},
		{style: button, text: themeImportCopy},
		{style: button, text: themeExportCopy},
		{style: pal.accentBold, text: keptName},
	})
	cv.Mark(cols[0], titleRow, canvas.Width(themeNewCopy), 1, themeNewZone{})
	cv.Mark(cols[1], titleRow, canvas.Width(themeImportCopy), 1, themeImportZone{})
	cv.Mark(cols[2], titleRow, canvas.Width(themeExportCopy), 1, themeExportZone{})
	cv.Text(pane.col, titleRow+1, canvas.Fit(themeNote, pane.width), pal.dim, -1)

	listTop := pane.row + themeListTop
	visible := max(min(len(state.choices), pane.height-appearanceRows, themeListRows), 0)
	below := listTop + visible

	drawRule(cv, pane.col, listTop-1, pane.width, pal.border)
	drawThemeList(cv, &rect{col: pane.col, row: listTop, width: pane.width, height: visible}, state, pal)
	drawRule(cv, pane.col, below, pane.width, pal.border)
	cv.Text(pane.col, below+previewGap, canvas.Fit(previewHint, pane.width), pal.dim, -1)
	drawAppearanceChoice(cv, &rect{col: pane.col, row: below + choiceGap, width: pane.width, height: 1}, state, pal)
	cv.Text(pane.col, below+choiceGap+1, canvas.Fit(appearanceNote, pane.width), pal.dim, -1)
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
func drawAppearanceChoice(cv *canvas.Canvas, line *rect, state *settingsState, pal *palette) {
	title := pal.text
	if state.focus == focusAppearance && !state.listFocus {
		cv.Fill(line.col, line.row, line.width, 1, pal.cursor)

		title = pal.cursorBold
	}

	cv.Text(line.col, line.row, appearanceTitle, title, line.width)

	modes := appearanceModes()
	pills := make([]segment, 0, len(modes))

	for _, mode := range modes {
		style := pal.style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == state.pick.mode {
			style = pal.style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, segment{style: style, text: " " + appearanceLabel(mode) + " "})
	}

	cols := drawRightAligned(cv, line.col+line.width, line.row, pillGap, pills)

	for i, mode := range modes {
		cv.Mark(cols[i], line.row, canvas.Width(pills[i].text), 1, appearanceZone{mode: mode})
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
func drawRightAligned(cv *canvas.Canvas, end, row, gap int, segments []segment) []int {
	width := gap * (len(segments) - 1)
	for _, seg := range segments {
		width += canvas.Width(seg.text)
	}

	col := end - width
	cols := make([]int, 0, len(segments))

	for _, seg := range segments {
		cols = append(cols, col)

		col += cv.Text(col, row, seg.text, seg.style, -1) + gap
	}

	return cols
}
