// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/appearance"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/settings/logs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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
)

// Draw draws the Settings panel. The sections are at the left, with the one under the list's
// cursor selected. A divider follows, and that section is at the right. It is the Appearance
// section with the theme list and the appearance choice, or the lines of another section.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - frame: unused, as the sections show no playback.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, _ *view.Frame, pal *style.Palette) {
	state := s

	inside := style.DrawPanel(cv, area, &style.Panel{
		Title: caption.SettingsLabel, Count: "",
		Picked: "", Footer: "", Toolbar: nil, Menus: nil, Background: theme.Background,
		CountCells: 0, Dashes: 0, Focused: true,
	}, pal)

	drawSections(cv, &inside, state, pal)

	divider := inside.Col + sectionsWidth
	for row := inside.Row; row < inside.Row+inside.Height-1; row++ {
		cv.Text(divider, row, style.EdgeVertical, pal.Border, 1)
	}

	paneCol := divider + 1 + paneGap
	paneEnd := inside.Col + inside.Width - paneGap
	right := layout.Rect{Col: paneCol, Row: inside.Row, Width: paneEnd - paneCol, Height: inside.Height}

	if state.section == sectionLog {
		right.Height = max(inside.Height-1, 0)
		state.logs.Draw(cv, &right, !state.listFocus, pal)

		return
	}

	if state.section == sectionAppearance {
		focus := appearance.FocusSection
		if state.listFocus {
			focus = appearance.FocusList
		}

		state.appearance.Draw(cv, &right, focus, pal)

		return
	}

	spot := pane.Look{Cursor: -1, Button: state.button}
	lines := state.lines()

	if stops := pane.Stops(lines); !state.listFocus && len(stops) > 0 {
		spot.Cursor = stops[state.stop()]
	}

	right.Height = max(inside.Height-1, 0)
	pane.Draw(cv, &right, lines, &spot, pal)
}

// sectionNames returns the names of the settings sections, in display order.
//
// Returns:
//   - []string: the section names.
func sectionNames() []string {
	return []string{
		"Playback", "Library", caption.AppearanceCopy, "Sources", "Scrobbling", "Desktop", "Advanced", logs.TitleCopy,
	}
}

// drawSections draws the section list below a blank row, with the section under its cursor
// selected. The selected section has an accent marker at the left edge. It is drawn on the
// alternate surface while the section's own controls have focus, as the boards show a selected
// section. It is drawn in the selection colors while the list has focus. A click on a section
// opens it.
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

		if section(i) == state.section {
			cv.Fill(inside.Col, row, sectionsWidth, 1, fill)
			cv.Text(inside.Col, row, style.GlyphSelected, mark, 1)

			paint = bold
		}

		cv.Text(inside.Col+sectionNameInset, row, name, paint, sectionsWidth-sectionNameInset)
		cv.MarkHover(inside.Col, row, sectionsWidth, 1, sectionZone{at: section(i)})
	}
}
