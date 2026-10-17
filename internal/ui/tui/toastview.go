// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Toast layout, from the notifications and toast component boards.
const (
	// toastWidth is the width of a toast, including its border.
	toastWidth = 50
	// toastHeight is the height of a toast: its top border, its body and its bottom border.
	toastHeight = 3
	// toastInset is how far the stack sits from the right and bottom edges of its panel: the
	// panel border and one blank cell.
	toastInset = 2
	// toastMarkInset is how far the mark sits from a toast's left edge: the corner, one rule
	// cell and a space.
	toastMarkInset = 3
	// toastTitleInset is how far the title sits from a toast's left edge: the mark and the space
	// after it follow the mark inset.
	toastTitleInset = toastMarkInset + 2
	// toastTitleChrome is how many cells of the top border hold no title: the title inset, the
	// space after the title, at least one rule cell and the corner.
	toastTitleChrome = toastTitleInset + 3
	// toastBodyInset is how far the body sits from a toast's left edge: the border and a space.
	toastBodyInset = 2
	// toastBodyChrome is how many cells of the body row hold no body: the border and a space on
	// either side.
	toastBodyChrome = 2 * toastBodyInset
	// toastGutter is the blank cell kept on either side of a toast, so the text under it never
	// touches its border.
	toastGutter = 1
)

// drawToasts draws the stack over the bottom right of a panel, the newest toast at the bottom.
// Each toast is a box in its kind's color, with the mark and title in the top border and the
// body inside, on the surface color, and with a blank cell of the panel background on either
// side. A panel too short for every toast shows the newest ones that fit, and a panel too
// narrow for the full width gets narrower toasts with their texts cut short. A click on a toast
// dismisses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel the stack sits in, including its border.
//   - state: the toasts to show.
//   - pal: the styles to draw with.
func drawToasts(cv *canvas.Canvas, area *layout.Rect, state *toastState, pal *style.Palette) {
	right := area.Col + area.Width - 1 - toastInset
	bottom := area.Row + area.Height - 1 - toastInset
	// The toasts fit between the top border and the bottom inset, and between the left border
	// and the right inset with a gutter cell to spare.
	width := min(toastWidth, right-area.Col-toastGutter)
	count := min(len(state.shown), (bottom-area.Row)/toastHeight)

	if width <= toastTitleChrome || count <= 0 {
		return
	}

	skipped := len(state.shown) - count
	shown := state.shown[skipped:]

	for i := range shown {
		box := layout.Rect{
			Col:    right - width + 1,
			Row:    bottom - (count-i)*toastHeight + 1,
			Width:  width,
			Height: toastHeight,
		}

		drawToast(cv, &box, &shown[i], pal)
		cv.Mark(box.Col, box.Row, box.Width, box.Height, toastZone{index: skipped + i})
	}
}

// drawToast draws one toast: the gutter on either side, the box in the kind's color, the mark
// and the bold title in the top border, and the muted body inside.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the toast goes, including its border.
//   - item: the toast.
//   - pal: the styles to draw with.
func drawToast(cv *canvas.Canvas, box *layout.Rect, item *toast, pal *style.Palette) {
	mark, tone := item.kind.look()
	edge := pal.Style(tone, theme.Surface, false)
	fill := pal.Style(theme.Text, theme.Surface, false)
	gutter := pal.Style(theme.Text, theme.Background, false)

	cv.Fill(box.Col-toastGutter, box.Row, box.Width+2*toastGutter, box.Height, gutter)
	style.DrawRoundBox(cv, box, edge, fill)

	title := canvas.Fit(item.title, box.Width-toastTitleChrome)
	titleCol := box.Col + toastTitleInset

	cv.Text(box.Col+toastMarkInset-1, box.Row, " ", fill, 1)
	cv.Text(box.Col+toastMarkInset, box.Row, mark, edge, 1)
	cv.Text(titleCol-1, box.Row, " ", fill, 1)

	end := titleCol + cv.Text(titleCol, box.Row, title, pal.Style(theme.Text, theme.Surface, true), -1)

	cv.Text(end, box.Row, " ", fill, 1)

	bodyWidth := box.Width - toastBodyChrome

	cv.Text(
		box.Col+toastBodyInset, box.Row+1, canvas.Fit(item.body, bodyWidth),
		pal.Style(theme.TextMuted, theme.Surface, false), bodyWidth,
	)
}
