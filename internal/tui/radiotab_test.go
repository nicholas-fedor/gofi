// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
)

// errEditor stands in for a station the editor refuses.
var errEditor = errors.New("the station editor refused")

// TestRadioZones covers the Radio view. A click selects a station, and the wheel moves the cursor.
// A double-click plays a station. The buttons take clicks as their keys do. They open nothing in a
// model with no station editor and no directory.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	useRadio(r.m, radioBoardLister())
	drain(t, r.m, send(r.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.clickText(t, "◎ Radio", 0)

	r.clickText(t, "NTS Radio 1", 0)
	assert.Equal(t, 2, r.m.view.radio.Cursor())

	col, row := r.cellOf(t, "NTS Radio 1", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 1, r.m.view.radio.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
		return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "SomaFM · Groove Salad", 0)
	r.doubleClick(t, col, row)

	col, row = r.cellOf(t, "+ Add station", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.New}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")

	col, row = r.cellOf(t, "Import", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.Import}, r.tagAt(col, row))

	col, row = r.cellOf(t, "Browse", 0)
	assert.Equal(t, radio.ButtonZone{Key: keymap.Browse}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")
	assert.False(t, r.m.view.radio.Browsing(), "a model with no directory offers no Browse")
}
