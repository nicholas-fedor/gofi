// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package confirm

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestDialogDraw covers the confirm dialog drawn in the middle of the area above the player, as
// wide as its widest line needs. The title is in its top border, with the lines below it. Cancel
// and the action take clicks at its bottom right.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	taken := 0
	ask := confirmed(&taken)
	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	ask.Draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[11], "╭─ Remove ~/Music ─")
	assert.Contains(t, rows[13], noScanCopy)
	assert.Contains(t, rows[14], leaveCopy)
	assert.Contains(t, rows[16], "Cancel    Remove")

	zones := cv.Zones()
	tags := make([]any, 0, len(zones))

	for _, zone := range zones {
		tags = append(tags, zone.Tag)
	}

	assert.Contains(t, tags, dialog.ControlZone{Index: CancelControl})
	assert.Contains(t, tags, dialog.ControlZone{Index: ActionControl})
}
