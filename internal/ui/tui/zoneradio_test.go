// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// clickRadio clicks the first zone with a tag in the rig's frame, after the double-click time,
// and runs what the click starts.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - tag: the zone's tag.
func clickRadio(t *testing.T, r *radioRig, tag any) {
	t.Helper()

	col, row := zoneCell(t, r.m, tag)
	r.m.pointer.at = r.m.pointer.at.Add(-time.Hour)

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
}

// zoneCell returns the first cell of the zone with a tag in the frame the model keeps.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - tag: the zone's tag.
//
// Returns:
//   - int: the column.
//   - int: the row.
func zoneCell(t *testing.T, m *Model, tag any) (int, int) {
	t.Helper()

	for _, zone := range m.pointer.zones {
		if zone.Tag == tag {
			return zone.Col, zone.Row
		}
	}

	require.Failf(t, "no zone", "%#v", tag)

	return 0, 0
}

// TestRadioButtonClicks covers the Radio panel's buttons doing what their keys do: Add station
// and Import opening their dialogs, and Browse opening Browse.
func TestRadioButtonClicks(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	clickRadio(t, r, radioButtonZone{key: radioNewKey})
	assert.IsType(t, &stationdialog.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radioButtonZone{key: radioImportKey})
	assert.IsType(t, &stationimport.Dialog{}, r.m.view.dialog)
	r.key(t, keymap.Esc)

	clickRadio(t, r, radioButtonZone{key: radioBrowseKey})
	assert.True(t, r.m.view.radio.browsing())
}

// TestBrowseClicks covers the mouse over Browse: a click on a station selects it, the wheel moves
// the cursor, a double-click plays the station, a click on the search field puts the focus in it,
// a click on a picker opens its menu and a click on an entry picks it, and a click on the back
// hint goes back to the Radio list.
func TestBrowseClicks(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.key(t, radioBrowseKey)

	clickRadio(t, r, browseRowZone{index: 3})
	assert.Equal(t, 3, r.m.view.radio.browse.pos.Cursor)

	col, row := zoneCell(t, r.m, browseRowZone{index: 3})
	drain(t, r.m, send(r.m, tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown}))
	assert.Equal(t, 4, r.m.view.radio.browse.pos.Cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "Ellinikos 93.2"
	}), 0).Return(nil).Once()

	col, row = zoneCell(t, r.m, browseRowZone{index: 4})
	r.m.pointer.at = r.m.pointer.at.Add(-time.Hour)
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Len(t, r.noter.notes, 1, "the play is noted for its click")

	clickRadio(t, r, browseSearchZone{})
	assert.True(t, r.m.view.radio.typing())
	r.key(t, keymap.Esc)

	clickRadio(t, r, browsePickerZone{kind: pickTag})
	require.True(t, r.m.view.radio.picking())
	assert.True(t, r.m.view.menuOpen())

	clickRadio(t, r, menuItemZone{index: 1})
	assert.Equal(t, "eclectic", r.m.view.radio.browse.filters.tag)
	assert.False(t, r.m.view.radio.picking())

	clickRadio(t, r, browsePickerZone{kind: pickSort})
	require.True(t, r.m.view.radio.picking())

	// A click outside the open menu closes it, as it closes the other menus.
	clickRadio(t, r, browseRowZone{index: 0})
	assert.False(t, r.m.view.radio.picking())

	clickRadio(t, r, browseBackZone{})
	assert.False(t, r.m.view.radio.browsing())
}

// TestBrowseZonesClosed covers Browse's zones doing nothing once Browse has closed, as a click
// that arrives late does.
func TestBrowseZonesClosed(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	assert.Nil(t, browseRowZone{index: 0}.click(r.m))
	assert.Nil(t, browseRowZone{index: 0}.open(r.m))
	assert.Nil(t, browseRowZone{index: 0}.scroll(r.m, keymap.Down))
	assert.Nil(t, browsePickerZone{kind: pickTag}.click(r.m))
	assert.False(t, r.m.view.radio.browsing())
}
