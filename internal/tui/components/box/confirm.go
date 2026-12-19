// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Confirm is a dialog that asks before an action is taken. It is drawn as the flow dialogs are:
//   - a box in the focus color on the surface.
//   - the title in its top border.
//   - its lines of text.
//   - a Cancel button beside the primary one at its bottom right.
type Confirm struct {
	// CancelTag is the zone a click on Cancel hits.
	CancelTag any
	// ActionTag is the zone a click on the primary button hits.
	ActionTag any
	// Title is the text in the top border, such as "Remove Navidrome".
	Title string
	// Action names the primary button, such as "Remove".
	Action string
	// Lines are the rows of text, each in its own style on the surface.
	Lines []style.Segment
}

// DrawConfirm draws a confirm dialog in the middle of area, over whatever is there. It is as wide
// as its widest line needs and at least MinWidth. Lines too long for area are cut short. Its
// buttons take clicks with their tags, and its box keeps the clicks on it from what is under it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel the dialog shows over, including its border.
//   - ask: the dialog.
//   - pal: the styles to draw with.
func DrawConfirm(cv *canvas.Canvas, area *layout.Rect, ask *Confirm, pal *style.Palette) {
	cancel, action := " "+CancelCopy+" ", " "+ask.Action+" "

	buttons := canvas.Width(cancel) + ButtonGap + canvas.Width(action)
	content := max(canvas.Width(ask.Title)+style.BorderCells, buttons)

	for _, line := range ask.Lines {
		content = max(content, canvas.Width(line.Text))
	}

	width := min(max(content+Insets, MinWidth), area.Width-2*margin)
	height := len(ask.Lines) + Chrome
	box := layout.Rect{
		Col: area.Col + (area.Width-width)/2, Row: area.Row + (area.Height-height)/2, Width: width, Height: height,
	}

	surface := pal.Style(theme.Text, theme.Surface, false)
	drawFrame(cv, &box, ask.Title, pal)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, Zone{})

	textWidth := width - Insets
	for i, line := range ask.Lines {
		cv.Text(box.Col+Inset, box.Row+TextRow+i, canvas.Fit(line.Text, textWidth), line.Style, textWidth)
	}

	row := box.Row + height - 1 - ButtonsUp
	end := box.Col + width - Inset - canvas.Width(action)

	cv.Text(end, row, action, pal.Style(theme.AccentFg, theme.Accent, true), -1)
	cv.Text(end-ButtonGap-canvas.Width(cancel), row, cancel, surface, -1)
	cv.MarkHover(end, row, canvas.Width(action), 1, ask.ActionTag)
	cv.MarkHover(end-ButtonGap-canvas.Width(cancel), row, canvas.Width(cancel), 1, ask.CancelTag)
}
