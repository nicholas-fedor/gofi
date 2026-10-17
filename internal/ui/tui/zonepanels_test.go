// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestQueueZones covers the Queue view: a click selects an entry, the wheel moves the cursor, a
// double-click plays an entry, and the toolbar's buttons shuffle the entries up next, change the
// repeat mode and clear the queue, as their keys do.
func TestQueueZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "≡ Queue", 0)
	require.Equal(t, tabQueue, r.m.view.tab)

	r.clickText(t, "Black Milk", 0)
	assert.Equal(t, 2, r.m.view.queue.position(&r.m.state))

	col, row := r.cellOf(t, "Black Milk", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, r.m.view.queue.position(&r.m.state))

	mock.InOrder(
		r.ctrl.EXPECT().Jump(mock.Anything, uint64(5)).Return(nil).Once(),
		r.ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once(),
		r.ctrl.EXPECT().SetRepeat(mock.Anything, playback.RepeatOne).Return(nil).Once(),
		r.ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once(),
	)

	col, row = r.cellOf(t, "Group Four", 0)
	r.doubleClick(t, col, row)

	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, style.GlyphRepeat+" Repeat", 0)
	r.clickText(t, " Clear ", 0)
}

// TestRadioZones covers the Radio view: a click selects a station, the wheel moves the cursor, a
// double-click plays a station, and the buttons take clicks as their keys do, which open nothing
// in a model with no station editor and no directory.
func TestRadioZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "◎ Radio", 0)
	drain(t, r.m, send(r.m, radioStationsMsg{err: nil, stations: radioBoardStations()}))

	r.clickText(t, "NTS Radio 1", 0)
	assert.Equal(t, 2, r.m.view.radio.pos.Cursor)

	col, row := r.cellOf(t, "NTS Radio 1", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 1, r.m.view.radio.pos.Cursor)

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) == 1 && items[0].Title == "SomaFM · Groove Salad"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "SomaFM · Groove Salad", 0)
	r.doubleClick(t, col, row)

	col, row = r.cellOf(t, "+ Add station", 0)
	assert.Equal(t, radioButtonZone{key: radioNewKey}, r.tagAt(col, row))
	assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))

	col, row = r.cellOf(t, "Import", 0)
	assert.Equal(t, radioButtonZone{key: radioImportKey}, r.tagAt(col, row))

	col, row = r.cellOf(t, "Browse", 0)
	assert.Equal(t, radioButtonZone{key: radioBrowseKey}, r.tagAt(col, row))
	assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.False(t, r.m.view.radio.browsing(), "a model with no directory offers no Browse")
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

// TestSourcesZones covers the Sources view: a click focuses a card, a double-click and the card's
// button test the server, and the border's Add source button asks to add a source.
func TestSourcesZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "SOURCES", 0)
	require.Equal(t, tabSources, r.m.view.tab)

	serverCol, serverRow := r.cellOf(t, "╭─ server 1", 0)
	r.click(t, serverCol+cardInset, serverRow+cardDetailsRow)
	assert.Equal(t, 1, r.m.view.sources.cursor)

	localCol, localRow := r.cellOf(t, "╭─ Local", 0)
	r.wheel(t, localCol, localRow, tea.MouseWheelUp)
	assert.Zero(t, r.m.view.sources.cursor, "the wheel moves between the cards")

	r.wheel(t, localCol, localRow, tea.MouseWheelDown)
	r.click(t, localCol, localRow)
	assert.Zero(t, r.m.view.sources.cursor)

	r.doubleClick(t, serverCol, serverRow)
	assert.Equal(t, 1, r.tested.tests, "a double-click tests the server")

	r.clickText(t, " "+testCopy+" ", 0)
	assert.Equal(t, 2, r.tested.tests, "the card's button tests the server")

	col, row := r.cellIn(t, "+ "+addSourceCopy, 1, sidebarWidth)
	assert.Equal(t, addSourceMsg{}, r.clickMsg(t, col, row))
}

// TestRemoveDialogZones covers the remove dialog: it keeps every click outside it from the zones
// under it and drops the wheel, Cancel closes it, and Remove removes the source.
func TestRemoveDialogZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "SOURCES", 0)

	col, row := r.cellOf(t, "╭─ server 1", 0)
	r.click(t, col, row)
	drain(t, r.m, send(r.m, keyRune('x')))
	require.NotEmpty(t, r.m.view.sources.removing)

	r.clickText(t, "◉ Albums", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, tabSources, r.m.view.tab, "the dialog keeps the click from the sidebar")
	assert.Equal(t, 1, r.m.view.sources.cursor, "and the wheel from the cards")

	r.clickText(t, " "+dialog.CancelCopy+" ", 0)
	assert.Empty(t, r.m.view.sources.removing)

	drain(t, r.m, send(r.m, keyRune('x')))

	_, buttons := r.cellOf(t, " "+dialog.CancelCopy+" ", 0)
	col, row = r.cellIn(t, " "+removeCopy+" ", buttons, 0)
	r.click(t, col, row)
	assert.Equal(t, []string{"server:1"}, r.admin.removed)
}
