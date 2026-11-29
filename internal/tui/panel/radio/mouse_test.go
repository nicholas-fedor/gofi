// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// TestRadioClicks covers the mouse on the view's zones:
//   - a click selects a station.
//   - the wheel moves the cursor.
//   - a double-click plays a station.
//   - a button does what its key does.
//   - the zones that are not the view's are left to the caller.
func TestRadioClicks(t *testing.T) {
	t.Parallel()

	player := &fakePlayer{}
	s := radioWith(t, player, 27)

	cmd, ok := s.Click(rowZone{Index: 2})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.pos.Cursor)

	cmd, ok = s.Scroll(rowZone{Index: 2}, keymap.Up)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 1, s.pos.Cursor)

	cmd, ok = s.DoubleClick(rowZone{Index: 0})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	require.Len(t, player.played, 1)
	assert.Equal(t, "SomaFM · Groove Salad", player.played[0][0].Title)

	cmd, ok = s.Click(ButtonZone{Key: keymap.Import})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.ImportStationsMsg{Known: knownStations()}, cmd(), "a button does what its key does")

	_, ok = s.DoubleClick(ButtonZone{Key: keymap.Browse})
	assert.False(t, ok, "a double-click on a button opens nothing more")

	_, ok = s.Scroll(ButtonZone{Key: keymap.Browse}, keymap.Down)
	assert.False(t, ok)

	for _, tag := range []any{nil, failMsg{err: nil}} {
		_, ok = s.Click(tag)
		assert.False(t, ok)

		_, ok = s.DoubleClick(tag)
		assert.False(t, ok)

		_, ok = s.Scroll(tag, keymap.Down)
		assert.False(t, ok)
	}
}

// TestBrowseZonesClosed covers the zones of Browse once it has closed, or before it opens.
//
// A click on a found station or a filter is the view's but does nothing, as do a double-click and
// the wheel over a station, and Browse stays closed. A view without a directory has no Browse, so
// it leaves those zones to the caller.
func TestBrowseZonesClosed(t *testing.T) {
	t.Parallel()

	lister := &fakeLister{stations: boardStations(), err: nil}
	lineup := &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}
	rs := New(runtimeOf(t, &fakePlayer{}, time.Now, lineup), &Deps{
		Stations: lister, Favorites: lister, Decoder: radio.Decoder,
		Directory: radio.NewDirectory(radio.BrowseStations()), Noter: nil, Adder: nil,
	})

	for _, tag := range []any{browse.FoundZone{Index: 0}, browse.FilterZone{Picker: filters.PickTag}} {
		cmd, ok := rs.Click(tag)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	cmd, _ := rs.DoubleClick(browse.FoundZone{Index: 0})
	assert.Nil(t, cmd)

	cmd, _ = rs.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.Nil(t, cmd)
	assert.False(t, rs.browse.Showing())

	without := newWith(t, lister, &fakePlayer{}, time.Now)

	for _, forward := range []func(tag any) (tea.Cmd, bool){without.Click, without.DoubleClick} {
		_, ok := forward(browse.FoundZone{Index: 0})
		assert.False(t, ok, "a view without a directory has no Browse")
	}

	_, ok := without.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.False(t, ok)
}

// TestRadioBrowsePointer covers the mouse while Browse shows:
//   - a click on a station Browse found selects it, and a double-click plays it.
//   - while a picker's menu shows, a click on an entry picks it, a click in its box keeps it
//     open, the wheel over it moves its cursor, a double-click does nothing, and a click
//     elsewhere closes it.
func TestRadioBrowsePointer(t *testing.T) {
	t.Parallel()

	s, dir, _ := browsingRadio(t)

	cmd, ok := s.Click(browse.FoundZone{Index: 2})
	require.True(t, ok)
	settleView(t, s, cmd)

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, radio.BrowseStations()[2].Name, row.Found.Name)

	cmd, ok = s.DoubleClick(browse.FoundZone{Index: 2})
	require.True(t, ok)
	settleView(t, s, cmd)
	player, ok := s.rt.Player.(*fakePlayer)
	require.True(t, ok)
	assert.Len(t, player.played, 1, "a double-click plays the station")

	cmd, ok = s.Click(browse.FilterZone{Picker: filters.PickCodec})
	require.True(t, ok)
	settleView(t, s, cmd)
	require.True(t, s.Menu())

	cmd, ok = s.Click(menu.BoxZone{})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, s.Menu(), "a click in the box keeps the menu open")

	_, ok = s.Scroll(browse.ChoiceZone{Index: 0}, keymap.Down)
	assert.True(t, ok, "the wheel moves the menu's cursor")

	_, ok = s.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.True(t, ok, "the wheel elsewhere goes to the menu")
	assert.True(t, s.Menu(), "the wheel leaves the menu open")

	cmd, ok = s.DoubleClick(browse.FoundZone{Index: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = s.Click(nil)
	assert.True(t, ok)
	assert.False(t, s.Menu(), "a click elsewhere closes the menu")

	asked := len(dir.Asked())

	cmd, ok = s.Click(browse.FilterZone{Picker: filters.PickCodec})
	require.True(t, ok)
	settleView(t, s, cmd)

	cmd, _ = s.Click(browse.ChoiceZone{Index: 1})
	settleView(t, s, cmd)
	assert.False(t, s.Menu())
	require.Len(t, dir.Asked(), asked+1, "a click on an entry picks it")
	assert.Equal(t, "MP3", dir.Asked()[asked].Codec)
}
