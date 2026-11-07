// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/widget/dialog"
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
	dialog.DrawConfirm(cv, area, &dialog.Confirm{
		CancelTag: dialog.ControlZone{Index: RemoveCancelControl},
		ActionTag: dialog.ControlZone{Index: RemoveConfirmControl},
		Title:     dialog.RemoveCopy + " " + d.station.Name,
		Action:    dialog.RemoveCopy,
		Lines:     []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: d.station.URL}},
	}, pal)
}
