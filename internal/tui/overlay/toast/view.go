// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"math"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Zone is a toast, which a click dismisses.
type Zone struct {
	// Index is the toast's place in the stack, oldest first.
	Index int
}

// Toast layout, from the notifications and toast component boards.
const (
	// toastWidth is the width of a toast, including its border.
	toastWidth = 50
	// toastHeight is the height of a toast, which is its top border, its body, and its bottom
	// border.
	toastHeight = 3
	// toastInset is how far the stack sits from the right and bottom edges of its panel. It covers
	// the panel border and one blank cell.
	toastInset = 2
	// toastMarkInset is how far the mark sits from a toast's left edge. It covers the corner, one
	// rule cell, and a space.
	toastMarkInset = 3
	// toastTitleInset is how far the title sits from a toast's left edge. It covers the mark inset,
	// the mark, and the space after it.
	toastTitleInset = toastMarkInset + 2
	// toastTitleChrome is how many cells of the top border have no title. Those are the title
	// inset, the space after the title, at least one rule cell, and the corner.
	toastTitleChrome = toastTitleInset + 3
	// toastBodyInset is how far the body sits from a toast's left edge. It covers the border and a
	// space.
	toastBodyInset = 2
	// toastBodyChrome is how many cells of the body row the border and a space on either side take.
	toastBodyChrome = 2 * toastBodyInset
	// toastGutter is the blank cell kept on either side of a toast, so the text under it never
	// touches its border.
	toastGutter = 1
	// BodyWidth is how many cells the body of a toast at its full width shows. A caller can cut a
	// long body, such as a path, to keep the end that matters.
	BodyWidth = toastWidth - toastBodyChrome
)

// Draw draws the stack over the bottom right of a panel, the newest toast at the bottom.
//
// Each toast is a box in its kind's color on the surface color. The mark and title sit in the top
// border and the body inside. A blank cell of the panel background is on either side.
//
// A panel too short for every toast shows the newest ones that fit, and a panel too narrow for the
// full width gets narrower toasts with their texts cut short.
//
// A toast sliding in or out is drawn right of its place, cut at the panel's right border.
//
// Each toast takes the clicks on the cells it shows with its [Zone]. The caller dismisses the toast
// on such a click.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel the stack is drawn in, including its border.
//   - pal: the styles to draw with.
func (s *Stack) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	right := area.Col + area.Width - 1 - toastInset
	bottom := area.Row + area.Height - 1 - toastInset
	// The toasts fit between the top border and the bottom inset, and between the left border and
	// the right inset with a gutter cell to spare.
	width := min(toastWidth, right-area.Col-toastGutter)
	count := min(len(s.shown), (bottom-area.Row)/toastHeight)

	if width <= toastTitleChrome || count <= 0 {
		return
	}

	skipped := len(s.shown) - count
	shown := s.shown[skipped:]
	// A toast slides from its place until its left gutter is past the panel's right border.
	travel := width + toastInset
	border := area.Col + area.Width - 1

	for i := range shown {
		box := layout.Rect{
			Col:    right - width + 1,
			Row:    bottom - (count-i)*toastHeight + 1,
			Width:  width,
			Height: toastHeight,
		}

		offset := int(math.Round(s.away(&shown[i]) * float64(travel)))
		if offset >= travel {
			continue
		}

		// The toast is drawn on a canvas of its own, which is pasted on up to the border.
		own := canvas.New(box.Width+2*toastGutter, box.Height, canvas.Style{})
		local := layout.Rect{Col: toastGutter, Row: 0, Width: box.Width, Height: box.Height}

		drawToast(own, &local, &shown[i], pal)
		own.Mark(local.Col, local.Row, local.Width, local.Height, tag(skipped+i))

		col := box.Col - toastGutter + offset
		cv.Paste(own, col, box.Row, border-col)
	}
}

// away returns how far a toast is from its place as it slides in or out. It is 0 in its place, and
// 1 once it is out of sight. The toast eases in as it slides out and eases out as it slides in.
//
// Parameters:
//   - shown: the toast.
//
// Returns:
//   - float64: the share of the slide the toast is from its place, from 0 to 1.
func (s *Stack) away(shown *item) float64 {
	away := 1 - motion.EaseOut(s.motion.Progress(shown.Shown, slideSpan))

	if !shown.Expires.IsZero() && !s.motion.Now().Before(shown.Expires) {
		away = max(away, motion.EaseIn(s.motion.Progress(shown.Expires, slideSpan)))
	}

	return away
}

// tag returns the zone of a toast, for the stack to mark its toasts with.
//
// Parameters:
//   - index: the toast's place in the stack, oldest first.
//
// Returns:
//   - any: the toast's [Zone].
func tag(index int) any {
	return Zone{Index: index}
}

// drawToast draws one toast:
//   - the gutter on either side.
//   - the box in the kind's color.
//   - the mark in bold in the kind's color, and the bold title, in the top border.
//   - the muted body inside.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the toast goes, including its border.
//   - item: the toast.
//   - pal: the styles to draw with.
func drawToast(cv *canvas.Canvas, box *layout.Rect, item *item, pal *style.Palette) {
	mark, tone := lookOf(item.Kind)
	edge := pal.Style(tone, theme.Surface, false)
	fill := pal.Style(theme.Text, theme.Surface, false)
	gutter := pal.Style(theme.Text, theme.Background, false)

	cv.Fill(box.Col-toastGutter, box.Row, box.Width+2*toastGutter, box.Height, gutter)
	style.DrawRoundBox(cv, box, edge, fill)

	title := canvas.Fit(item.Title, box.Width-toastTitleChrome)
	titleCol := box.Col + toastTitleInset

	cv.Text(box.Col+toastMarkInset-1, box.Row, " ", fill, 1)
	cv.Text(box.Col+toastMarkInset, box.Row, mark, pal.Style(tone, theme.Surface, true), 1)
	cv.Text(titleCol-1, box.Row, " ", fill, 1)

	end := titleCol + cv.Text(titleCol, box.Row, title, pal.Style(theme.Text, theme.Surface, true), -1)

	cv.Text(end, box.Row, " ", fill, 1)

	bodyWidth := box.Width - toastBodyChrome

	cv.Text(
		box.Col+toastBodyInset, box.Row+1, canvas.Fit(item.Body, bodyWidth),
		pal.Style(theme.TextMuted, theme.Surface, false), bodyWidth,
	)
}
