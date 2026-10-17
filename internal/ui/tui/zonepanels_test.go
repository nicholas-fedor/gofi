// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
)

// TestRadioZones covers the Radio view: a click selects a station, the wheel moves the cursor, a
// double-click plays a station, and the buttons take clicks as their keys do, which open nothing
// in a model with no station editor and no directory.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	lister := &fakeRadioLister{stations: radioBoardStations(), mu: sync.Mutex{}}
	r.m.view.radio = newRadioView(r.m, lister.list)
	drain(t, r.m, send(r.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.clickText(t, "◎ Radio", 0)

	r.clickText(t, "NTS Radio 1", 0)
	assert.Equal(t, 2, r.m.view.radio.Cursor())

	col, row := r.cellOf(t, "NTS Radio 1", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 1, r.m.view.radio.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "SomaFM · Groove Salad", 0)
	r.doubleClick(t, col, row)

	col, row = r.cellOf(t, "+ Add station", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.AddStationKey}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")

	col, row = r.cellOf(t, "Import", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.ImportKey}, r.tagAt(col, row))

	col, row = r.cellOf(t, "Browse", 0)
	assert.Equal(t, radio.ButtonZone{Key: radio.BrowseKey}, r.tagAt(col, row))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Nil(t, r.m.view.dialog, "a model with no station editor opens no dialog")
	assert.False(t, r.m.view.browse.Showing(), "a model with no directory offers no Browse")
}

// TestDetailButtons covers the album detail's buttons: Play plays the album from its first
// track, Shuffle turns shuffle on and then does the same, Add to queue adds the album, and the
// back hint goes back to the album list.
func TestDetailButtons(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.shelf.detail)
	r.clickText(t, "Teardrop", 0)

	album := mock.MatchedBy(func(items []playback.Item) bool { return len(items) == len(detailTracks()) })

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
	)

	r.clickText(t, style.GlyphPlay+" Play", 0)
	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, "+ Add to queue", 0)

	r.clickText(t, detailBackHint, 0)
	assert.Nil(t, r.m.view.shelf.detail)
}

// TestDetailButtonsBeforeTracks covers the buttons while the tracks have not loaded, which do
// nothing.
func TestDetailButtonsBeforeTracks(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.local.tracks = nil

	col, row := r.cellOf(t, "Mezzanine", 0)
	r.doubleClick(t, col, row)
	require.NotNil(t, r.m.view.shelf.detail)

	for _, button := range []string{style.GlyphPlay + " Play", style.GlyphShuffle + " Shuffle", "+ Add to queue"} {
		col, row = r.cellOf(t, button, 0)
		assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}), button)
	}
}
