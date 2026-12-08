// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestRadioClicks covers the mouse on the view's zones:
//   - a click selects a station.
//   - the wheel scrolls the list and leaves the cursor on its station.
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

	cmd, ok = s.Scroll(rowZone{Index: 2}, keymap.Down)
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 2, s.pos.Cursor)

	cmd, ok = s.DoubleClick(rowZone{Index: 0})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())
	require.Len(t, player.played, 1)
	assert.Equal(t, "SomaFM · Groove Salad", player.played[0][0].Title)

	cmd, ok = s.Click(buttonZone{Key: keymap.Import})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.ImportStationsMsg{Known: knownStations()}, cmd(), "a button does what its key does")

	_, ok = s.DoubleClick(buttonZone{Key: keymap.Browse})
	assert.False(t, ok, "a double-click on a button opens nothing more")

	_, ok = s.Scroll(buttonZone{Key: keymap.Browse}, keymap.Down)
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

// TestRadioContext covers a right click on a station row selecting the station and giving its name
// with Play, Add to queue and Edit…, then Favorite, or Unfavorite on a favorite. A button has no
// menu.
func TestRadioContext(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)

	for at := range []int{0, 1, 2} {
		own, cmd, ok := s.Context(rowZone{Index: at})
		require.True(t, ok)
		assert.Nil(t, cmd)
		assert.Equal(t, at, s.pos.Cursor)
		assert.Equal(t, s.stations[at].Name, own.Title)

		favorite := caption.FavoriteLabel
		if s.stations[at].Favorite {
			favorite = caption.UnfavoriteLabel
		}

		assert.Equal(t, []menu.ContextItem{
			{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
			{Ask: nil, Label: caption.AddToQueueLabel, Key: keymap.Add},
			{Ask: nil, Label: caption.EditLabel, Key: keymap.Edit},
			{Ask: nil, Label: favorite, Key: keymap.Favorite},
		}, own.Entries, s.stations[at].Name)
	}

	_, _, ok := s.Context(buttonZone{Key: keymap.Browse})
	assert.False(t, ok)
}

// TestRadioBrowseContext covers a right click on a station Browse found selecting it and giving its
// name with Play and Add to stations, then Favorite. A zone Browse has no menu for gives none.
func TestRadioBrowseContext(t *testing.T) {
	t.Parallel()

	s, _, _ := browsingRadio(t)
	third := browseZone(t, s, radio.BrowseStations()[2].Name, "browse.foundZone {Index:2}")

	own, cmd, ok := s.Context(third)
	require.True(t, ok)
	settleView(t, s, cmd)

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, radio.BrowseStations()[2].Name, row.Found.Name)
	assert.Equal(t, radio.BrowseStations()[2].Name, own.Title)
	assert.Equal(t, []menu.ContextItem{
		{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter},
		{Ask: nil, Label: caption.AddToStationsLabel, Key: keymap.Add},
		{Ask: nil, Label: caption.FavoriteLabel, Key: keymap.Favorite},
	}, own.Entries)

	codec := browseZone(t, s, "codec any", fmt.Sprintf("browse.filterZone {Picker:%d}", filters.PickCodec))
	_, _, ok = s.Context(codec)
	assert.False(t, ok, "a picker")
}

// TestBrowseZonesClosed covers the zones of Browse once it has closed, or before it opens.
//
// A click on a found station or a filter is the view's but does nothing, as do a double-click and
// the wheel over a station, and Browse is still closed. A view without a directory has no Browse,
// so it leaves those zones to the caller.
func TestBrowseZonesClosed(t *testing.T) {
	t.Parallel()

	lister := &fakeLister{stations: boardStations(), err: nil}
	lineup := &fakeLineup{Catalog: nil, ctx: t.Context(), keys: nil, errs: nil}
	rs := New(runtimeOf(t, &fakePlayer{}, time.Now, lineup), &Deps{
		Stations: lister, Favorites: lister, Decoder: radio.Decoder,
		Directory: radio.NewDirectory(radio.BrowseStations()), Noter: nil, Adder: nil,
	})

	open, _, _ := browsingRadio(t)
	found := browseZone(t, open, radio.BrowseStations()[0].Name, "browse.foundZone {Index:0}")
	filter := browseZone(t, open, "tag any", fmt.Sprintf("browse.filterZone {Picker:%d}", filters.PickTag))

	for _, tag := range []any{found, filter} {
		cmd, ok := rs.Click(tag)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	cmd, _ := rs.DoubleClick(found)
	assert.Nil(t, cmd)

	cmd, _ = rs.Scroll(found, keymap.Down)
	assert.Nil(t, cmd)
	assert.False(t, rs.browse.Showing())

	without := newWith(t, lister, &fakePlayer{}, time.Now)

	for _, forward := range []func(tag any) (tea.Cmd, bool){without.Click, without.DoubleClick} {
		_, ok := forward(found)
		assert.False(t, ok, "a view without a directory has no Browse")
	}

	_, ok := without.Scroll(found, keymap.Down)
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
	first := browseZone(t, s, radio.BrowseStations()[0].Name, "browse.foundZone {Index:0}")
	third := browseZone(t, s, radio.BrowseStations()[2].Name, "browse.foundZone {Index:2}")
	codec := browseZone(t, s, "codec any", fmt.Sprintf("browse.filterZone {Picker:%d}", filters.PickCodec))

	cmd, ok := s.Click(third)
	require.True(t, ok)
	settleView(t, s, cmd)

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, radio.BrowseStations()[2].Name, row.Found.Name)

	cmd, ok = s.DoubleClick(third)
	require.True(t, ok)
	settleView(t, s, cmd)
	player, ok := s.rt.Player.(*fakePlayer)
	require.True(t, ok)
	assert.Len(t, player.played, 1, "a double-click plays the station")

	cmd, ok = s.Click(codec)
	require.True(t, ok)
	settleView(t, s, cmd)
	require.True(t, s.Menu())

	anyCodec := browseZone(t, s, " any  │", "browse.choiceZone {Index:0}")

	cmd, ok = s.Click(menu.BoxZone{})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.True(t, s.Menu(), "a click in the box keeps the menu open")

	_, ok = s.Scroll(anyCodec, keymap.Down)
	assert.True(t, ok, "the wheel moves the menu's cursor")

	s.Hover(anyCodec)
	assert.True(t, s.Menu(), "the pointer over a choice leaves the menu open")

	_, ok = s.Scroll(first, keymap.Down)
	assert.True(t, ok, "the wheel elsewhere goes to the menu")
	assert.True(t, s.Menu(), "the wheel leaves the menu open")

	cmd, ok = s.DoubleClick(first)
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = s.Click(nil)
	assert.True(t, ok)
	assert.False(t, s.Menu(), "a click elsewhere closes the menu")

	asked := len(dir.Asked())

	cmd, ok = s.Click(codec)
	require.True(t, ok)
	settleView(t, s, cmd)

	cmd, _ = s.Click(browseZone(t, s, " MP3  │", "browse.choiceZone {Index:1}"))
	settleView(t, s, cmd)
	assert.False(t, s.Menu())
	require.Len(t, dir.Asked(), asked+1, "a click on an entry picks it")
	assert.Equal(t, "MP3", dir.Asked()[asked].Codec)
}

// browseZone returns the tag of the zone of Browse under the first place text shows, as the Radio
// view draws it at the panel's size.
//
// It fails the test when the text is in no zone, or when the zone's type and fields are not want.
//
// Parameters:
//   - t: the test.
//   - s: the view, showing Browse.
//   - text: the text in the zone.
//   - want: the zone's type and fields, as the %T %+v verbs print them.
//
// Returns:
//   - any: the zone's tag.
func browseZone(t *testing.T, s *State, text, want string) any {
	t.Helper()

	area := radio.Panel()
	cv := drawnRadio(t, area.Col+area.Width, area.Row+area.Height, &playback.State{}, s)

	tag, marked := designtest.ZoneAt(t, cv, text)
	require.True(t, marked, "%q is in a zone", text)
	require.Equal(t, want, fmt.Sprintf("%T %+v", tag, tag), "the zone under %q", text)

	return tag
}

// TestRadioBackground covers a right click on the panel's background giving the Radio view's own
// menu: Add station…, Import M3U/PLS… and Refresh, with Browse where the view has the directory.
func TestRadioBackground(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)

	own, cmd, ok := s.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, title, own.Title)
	assert.Equal(t, []menu.ContextItem{
		{Ask: nil, Label: caption.AddStationLabel, Key: keymap.New},
		{Ask: nil, Label: caption.ImportStationsLabel, Key: keymap.Import},
		{Ask: nil, Label: caption.RefreshLabel, Key: keymap.Refresh},
	}, own.Entries, "no directory, no Browse")

	browsing, _, _ := browsingRadio(t)
	browsing.browse.Close()

	own, _, ok = browsing.Context(view.BackgroundZone{})
	require.True(t, ok)
	assert.Contains(t, own.Entries, menu.ContextItem{Ask: nil, Label: caption.BrowseLabel, Key: keymap.Browse})
}

// TestRadioCursorZone covers the zone the menu key opens a menu at: the station under the list's
// cursor, and the station under Browse's while Browse shows.
func TestRadioCursorZone(t *testing.T) {
	t.Parallel()

	s := radioWith(t, &fakePlayer{}, 27)
	_, _, ok := s.Context(rowZone{Index: 2})
	require.True(t, ok)
	assert.Equal(t, rowZone{Index: 2}, s.CursorZone())

	browsing, _, _ := browsingRadio(t)
	third := browseZone(t, browsing, radio.BrowseStations()[2].Name, "browse.foundZone {Index:2}")

	_, cmd, ok := browsing.Context(third)
	require.True(t, ok)
	settleView(t, browsing, cmd)
	assert.Equal(t, third, browsing.CursorZone())
}
