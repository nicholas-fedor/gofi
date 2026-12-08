// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Layout of the scrobbling link dialogs, from their boards.
const (
	// LinkWidth is the width of a link dialog, borders included.
	LinkWidth = 64
	// linkIntroRows is how far below a form's usual start a link dialog's form starts. The rows
	// between are the line that gives the page to visit and a blank row.
	linkIntroRows = 2
)

// DrawLinkIntro draws the intro line of a dialog, which gives the page to visit. The page shows
// in the accent, bold and underlined, as the Link Plex dialog draws its page.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box, including its border.
//   - lead: the text before the page.
//   - page: the page.
//   - tail: the text after the page, or "".
//   - pal: the styles to draw with.
func DrawLinkIntro(cv *canvas.Canvas, rect *layout.Rect, lead, page, tail string, pal *style.Palette) {
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, rect.Row+form.Top, lead, text, width)

	at += cv.Text(at, rect.Row+form.Top, page, link, max(col+width-at, 0))
	cv.Text(at, rect.Row+form.Top, tail, text, max(col+width-at, 0))
}

// DrawLinkForm draws a link dialog's form below its intro line: its fields, the status line,
// and the buttons at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box, including its border.
//   - fields: the fields, top down.
//   - status: the status line.
//   - buttons: the buttons at the right.
//   - pal: the styles to draw with.
func DrawLinkForm(cv *canvas.Canvas, rect *layout.Rect, fields []form.Field, status *form.Status, buttons []form.Button,
	pal *style.Palette,
) {
	below := *rect

	below.Row += linkIntroRows

	form.Draw(cv, &below, fields, status, nil, buttons, pal)
}

// LinkFormGaps returns the blank rows of a link dialog in the order a short area leaves them
// out. The blank rows of the form come first. They are the one below the top border and the
// others, which are below the intro line. The row below the intro line comes last.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - []int: the rows, counted from the top border.
func LinkFormGaps(fields int) []int {
	gaps := form.Gaps(fields)
	for i := range gaps {
		if gaps[i] > 1 {
			gaps[i] += linkIntroRows
		}
	}

	return append(gaps, form.Top+1)
}

// LinkFormHeight returns the height of a link dialog's form for its number of fields.
//
// Parameters:
//   - fields: the number of fields.
//
// Returns:
//   - int: the height, borders included.
func LinkFormHeight(fields int) int {
	return form.Height(fields) + linkIntroRows
}
