// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Draw draws the dialog in the middle of area: the station's name in its title, its stream URL,
// and Cancel beside Remove. Clicks on the buttons reach the dialog as an open dialog's controls
// do.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *RemoveDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box.DrawConfirm(cv, area, &box.Confirm{
		CancelTag: dialog.ControlZone{Index: RemoveCancelControl},
		ActionTag: dialog.ControlZone{Index: RemoveConfirmControl},
		Title:     box.RemoveCopy + " " + d.station.Name,
		Action:    box.RemoveCopy,
		Lines:     []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: d.station.URL}},
	}, pal)
}
