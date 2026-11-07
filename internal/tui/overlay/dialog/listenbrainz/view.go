// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Draw draws the dialog in the middle of area. It shows the line that names the page that shows
// the token and the masked User token field. Then come the status line and Cancel and Link at
// the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, signin.LinkWidth, signin.LinkFormHeight(1), pal)
	at := d.focus.At

	signin.DrawLinkIntro(cv, &rect, leadCopy, pageCopy, "", pal)
	signin.DrawLinkForm(cv, &rect, []form.Field{{
		Tag: dialog.ControlZone{Index: TokenControl}, Input: &d.token, Label: userTokenCopy,
		Focused: at == TokenControl,
	}}, &d.status, []form.Button{
		{
			Tag: dialog.ControlZone{Index: CancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == CancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: LinkControl}, Label: linkCopy, Kind: form.ButtonPrimary,
			Focused: at == LinkControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [signin.LinkFormGaps] gives them.
func (d *Dialog) Gaps() []int {
	return signin.LinkFormGaps(1)
}
