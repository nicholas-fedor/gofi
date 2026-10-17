// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// DrawLinkIntro draws the line of a dialog that names the page to visit, with the page in the
// accent, bold and underlined, as the Link Plex dialog draws its page.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box, including its border.
//   - lead: the text before the page.
//   - page: the page.
//   - tail: the text after the page, or "".
//   - pal: the styles to draw with.
func DrawLinkIntro(cv *canvas.Canvas, box *layout.Rect, lead, page, tail string, pal *style.Palette) {
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := pal.Style(theme.Text, theme.Surface, false)

	link := pal.Style(theme.Accent, theme.Surface, true)

	link.Underline = true

	at := col + cv.Text(col, box.Row+form.Top, lead, text, width)

	at += cv.Text(at, box.Row+form.Top, page, link, max(col+width-at, 0))
	cv.Text(at, box.Row+form.Top, tail, text, max(col+width-at, 0))
}
