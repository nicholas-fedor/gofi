// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// ChoicesRow is the row of the first option, counted from the dialog's top border, from the Link
// Plex board.
const ChoicesRow = 4

// Draw draws the options to choose from, the chosen one marked, with Cancel and Add source below.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - look: how the dialog shows, with the method whose approval offers the options.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, look *kind.Look, pal *style.Palette) {
	statusRow := s.StatusRow(look.Method.Code)
	rect := box.DrawBox(
		cv, area, look.Title, look.Width, statusRow+form.StatusToButtons+form.ButtonsToBottom+1, pal,
	)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	cv.Text(col, rect.Row+form.Top, look.Method.Code.Choose, pal.Style(theme.Text, theme.Surface, false), width)

	for i := range s.options {
		mark := style.GlyphNotChosen
		if i == s.chosen {
			mark = style.GlyphChosen
		}

		paint := pal.Style(theme.Text, theme.Surface, true)

		paint.Underline = look.Focus == i

		row := rect.Row + ChoicesRow + i
		cv.Text(col, row, mark, pal.Style(theme.Accent, theme.Surface, false), 1)

		name := width - style.BorderCells
		cv.Text(col+style.BorderCells, row, canvas.Fit(s.options[i], name), paint, name)
		cv.MarkHover(col, row, width, 1, dialog.ControlZone{Index: i})
	}

	form.DrawStatus(cv, col, rect.Row+statusRow, width, &look.Status, pal)

	buttons := layout.Rect{Col: col, Row: rect.Row + statusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil,
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: len(s.options)}, Label: box.CancelCopy, Kind: form.ButtonPlain,
				Focused: look.Focus == len(s.options),
			},
			{
				Tag: dialog.ControlZone{Index: len(s.options) + 1}, Label: caption.AddSourceLabel,
				Kind: form.ButtonPrimary, Focused: look.Focus == len(s.options)+1,
			},
		}, pal)
}

// StatusRow returns the row of the status line while the options show. That is the code's, or the
// row after the options when they extend to it.
//
// Parameters:
//   - code: how the code shows, with its status line's row.
//
// Returns:
//   - int: the row, counted from the dialog's top border.
func (s *State) StatusRow(code *kind.Code) int {
	return max(code.StatusRow, ChoicesRow+len(s.options)+1)
}
