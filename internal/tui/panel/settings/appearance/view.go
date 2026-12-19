// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Appearance section layout, from the 120x36 settings board.
const (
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

// Appearance section copy, from the 120x36 settings board.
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

// Draw draws the Appearance section.
//
// Its title comes first, then the Theme title with its New theme…, Import… and Export… buttons and
// the kept theme. The theme list follows between two rules, then the preview hint and the
// appearance choice.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the section goes.
//   - focus: where the Settings view's focus is.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, focus focus, pal *style.Palette) {
	state := s

	end := area.Col + area.Width

	cv.Text(area.Col, area.Row, caption.AppearanceCopy, pal.Title, area.Width)

	keptName := ""
	if row := state.rowOf(state.kept); row >= 0 {
		keptName = state.choices[row].theme.Name + style.MenuArrow
	}

	titleRow := area.Row + themeTitleRow
	button := pal.Style(theme.Text, theme.SurfaceAlt, false)

	cv.Text(area.Col, titleRow, themeTitle, pal.Text, area.Width)

	cols := style.DrawRightAligned(cv, end, titleRow, buttonGap, []style.Segment{
		{Style: button, Text: themeNewCopy},
		{Style: button, Text: themeImportCopy},
		{Style: button, Text: themeExportCopy},
		{Style: pal.AccentBold, Text: keptName},
	})
	cv.MarkHover(cols[0], titleRow, canvas.Width(themeNewCopy), 1, newThemeZone{})
	cv.MarkHover(cols[1], titleRow, canvas.Width(themeImportCopy), 1, importThemeZone{})
	cv.MarkHover(cols[2], titleRow, canvas.Width(themeExportCopy), 1, exportZone{})
	cv.Text(area.Col, titleRow+1, canvas.Fit(themeNote, area.Width), pal.Dim, -1)

	listTop := area.Row + themeListTop
	visible := max(min(len(state.choices), area.Height-appearanceRows, themeListRows), 0)
	below := listTop + visible

	style.DrawRule(cv, area.Col, listTop-1, area.Width, pal.Border)
	drawThemeList(cv, &layout.Rect{Col: area.Col, Row: listTop, Width: area.Width, Height: visible}, state,
		state.paneFocus(focus), pal)
	style.DrawRule(cv, area.Col, below, area.Width, pal.Border)
	cv.Text(area.Col, below+previewGap, canvas.Fit(previewHint, area.Width), pal.Dim, -1)

	choice := layout.Rect{Col: area.Col, Row: below + choiceGap, Width: area.Width, Height: 1}
	drawChoice(cv, &choice, state, state.paneFocus(focus), pal)
	cv.Text(area.Col, below+choiceGap+1, canvas.Fit(appearanceNote, area.Width), pal.Dim, -1)
}

// drawChoice draws the appearance choice, with its title at the left and Auto, Dark and Light at
// the right.
//
// The chosen one is on the accent. While the choice has focus, its row takes the selection colors.
// A click on a choice previews its appearance.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - line: where the row goes.
//   - state: the section.
//   - focus: the control of the section that has focus.
//   - pal: the styles to draw with.
func drawChoice(cv *canvas.Canvas, line *layout.Rect, state *State, focus appearanceFocus, pal *style.Palette) {
	title := pal.Text
	if focus == focusAppearance {
		cv.Fill(line.Col, line.Row, line.Width, 1, pal.Cursor)

		title = pal.CursorBold
	}

	cv.Text(line.Col, line.Row, caption.AppearanceCopy, title, line.Width)

	modes := theme.Modes()
	pills := make([]style.Segment, 0, len(modes))

	for _, mode := range modes {
		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if mode == state.pick.Mode {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + caption.AppearanceLabel(mode) + " "})
	}

	cols := style.DrawRightAligned(cv, line.Col+line.Width, line.Row, style.PillGap, pills)

	for i, mode := range modes {
		cv.MarkHover(cols[i], line.Row, canvas.Width(pills[i].Text), 1, ChoiceZone{Mode: mode})
	}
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
