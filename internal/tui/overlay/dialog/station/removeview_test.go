// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestRemoveDraw covers the dialog drawn as the Sources view's remove dialog is: the station's
// name in its title, its stream URL, and Cancel beside Remove. Clicks on the buttons reach the
// dialog as a flow dialog's controls do.
func TestRemoveDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := ntsRadio()
	d := NewRemove(deps(t, radio.NewStations()), &station)

	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	text := cv.Plain()
	assert.Contains(t, text, "╭─ Remove NTS Radio 1 ─")
	assert.Contains(t, text, station.URL)
	assert.Contains(t, text, " Cancel    Remove ")

	tags := zoneTags(cv)
	assert.Contains(t, tags, dialog.ControlZone{Index: RemoveCancelControl})
	assert.Contains(t, tags, dialog.ControlZone{Index: RemoveConfirmControl})
	assert.Contains(t, tags, box.Zone{})
	assert.Equal(t, 1, strings.Count(text, "Remove NTS Radio 1"))
}
