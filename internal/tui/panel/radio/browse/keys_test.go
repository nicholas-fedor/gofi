// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
)

// TestStationBrowsePlay covers enter playing the station under the cursor from its resolved stream,
// titled with its name and with its codec and bitrate.
//
// Enter first notes the station's ID, which lets its start be counted in the directory, and does
// nothing on no loaded station.
func TestStationBrowsePlay(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	cmd, ok := r.bs.Key(keymap.Enter)
	assert.True(t, ok)
	assert.Nil(t, cmd, "nothing has loaded to play")

	r.dir.Found[0].ResolvedURL = "https://stream.radioparadise.com/aac-320"
	settle(t, r.bs, r.bs.start())

	cmd, ok = r.bs.Key(keymap.Enter)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	require.Len(t, r.player.played, 1)
	item := r.player.played[0][0]
	assert.Equal(t, source.RadioKey, item.Source)
	assert.Equal(t, "https://stream.radioparadise.com/aac-320", item.Ref, "the resolved stream plays")
	assert.Equal(t, "Radio Paradise Main Mix (EU) 320k AAC", item.Title)
	assert.Equal(t, "AAC", item.Format.Codec)
	assert.Equal(t, 320, item.Format.Bitrate)
	assert.Equal(t, []string{"https://stream.radioparadise.com/aac-320=" + r.dir.Found[0].UUID}, r.noter.Notes())

	r.player.err = errPlayer

	failed, ok := r.bs.play()().(failMsg)
	require.True(t, ok)
	require.ErrorIs(t, failed.err, errPlayer)
}

// TestStationBrowseAdd covers a adding the station under the cursor with what the directory lists
// of it. That is its genre from its first tags, its country, its codec, its bitrate, and its ID.
func TestStationBrowseAdd(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	settle(t, r.bs, r.bs.point(radio.BrowseCursor))

	cmd, ok := r.bs.Key(keymap.Add)
	require.True(t, ok)
	assert.Equal(t, addedMsg{Err: nil, Name: "NTS Radio 1"}, cmd())

	nts := r.dir.Found[radio.BrowseCursor]
	assert.Equal(t, []string{"NTS Radio 1=" + nts.URL}, r.editor.Added)
	assert.Equal(t, stations.Details{
		Genre: "community radio / dj sets", Country: "GB", Codec: "MP3", UUID: nts.UUID, Kbps: 256,
	}, r.editor.Details[0])

	r.bs.adder = nil
	assert.Nil(t, r.bs.add(), "nothing adds stations")
}

// TestStationBrowseKeys covers the keys Browse takes and the ones it leaves:
//   - / puts the focus in the search field.
//   - f opens the tag picker, and ctrl+o the sort picker.
//   - the list keys move the cursor.
//   - the playback keys go to the caller.
func TestStationBrowseKeys(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	_, ok := r.bs.Key(keymap.Search)
	assert.True(t, ok)
	assert.True(t, r.bs.typing)

	r.bs.typing = false

	_, ok = r.bs.Key(keymap.Filter)
	assert.True(t, ok)
	assert.Equal(t, filters.PickerMenu{Kind: filters.PickTag, Cursor: 0, Open: true}, r.bs.filters.Menu())

	_, ok = r.bs.Key(keymap.SortMenu)
	assert.True(t, ok)
	assert.Equal(t, filters.PickSort, r.bs.filters.Menu().Kind)

	r.bs.filters.Close()

	_, ok = r.bs.Key(keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 1, r.bs.results.Cursor())

	for _, key := range []string{keymap.Space, "n", "q", keymap.Esc} {
		_, ok = r.bs.Key(key)
		assert.False(t, ok, key)
	}
}

// TestStationBrowseTyping covers the search field:
//   - text keys edit the search and start a pause.
//   - the pause of the last edit alone starts the search.
//   - enter starts it at once.
//   - esc, tab, and down give the focus back to the list.
func TestStationBrowseTyping(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	r.bs.typing = true

	require.NotNil(t, r.bs.TypeKey("n", "n"))
	require.NotNil(t, r.bs.TypeKey("t", "t"))
	assert.Nil(t, r.bs.TypeKey(keymap.Left, ""), "moving the caret starts no pause")
	assert.Nil(t, r.bs.TypeKey("ctrl+x", ""), "a key that types nothing starts no pause")
	assert.Nil(t, r.bs.TypeKey(keymap.Right, ""))
	require.NotNil(t, r.bs.TypeKey("s", "s"))
	assert.Equal(t, "nts", r.bs.query.Text())

	cmd, _ := r.bs.Update(tickMsg{typed: r.bs.typed - 1})
	assert.Nil(t, cmd, "an older pause starts nothing")

	cmd, _ = r.bs.Update(tickMsg{typed: r.bs.typed})
	settle(t, r.bs, cmd)

	asked := r.dir.Asked()
	assert.Equal(t, "nts", asked[len(asked)-1].Name)

	r.bs.TypeKey(keymap.Backspace, "")
	settle(t, r.bs, r.bs.TypeKey(keymap.Enter, ""))
	assert.False(t, r.bs.typing)

	asked = r.dir.Asked()
	assert.Equal(t, "nt", asked[len(asked)-1].Name, "enter searches at once")

	r.bs.typing = true
	assert.Nil(t, r.bs.TypeKey(keymap.Enter, ""), "enter with the search unchanged asks nothing")

	for _, key := range []string{keymap.Esc, keymap.NextFocus, keymap.Down} {
		r.bs.typing = true
		assert.Nil(t, r.bs.TypeKey(key, ""), key)
		assert.False(t, r.bs.typing, key)
	}

	assert.Nil(t, r.bs.Paste("x"), "a paste without the focus lands nowhere")

	r.bs.typing = true
	assert.NotNil(t, r.bs.Paste("x"))
	assert.Equal(t, "ntx", r.bs.query.Text())
}

// TestStationBrowseCountryQuery covers a country picked from its list asking for its code, and the
// sort by name running up.
func TestStationBrowseCountryQuery(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.CountryList = []directory.Count{{Name: "The United Kingdom", Code: "GB", Stations: 4000}}

	settle(t, r.bs, r.bs.openMenu(filters.PickCountry))
	settle(t, r.bs, r.bs.PickKey(keymap.Down))
	settle(t, r.bs, r.bs.PickKey(keymap.Enter))

	settle(t, r.bs, r.bs.openMenu(filters.PickSort))
	// The sort by name is the third entry of the sort picker's menu.
	r.bs.filters.Point(2)
	settle(t, r.bs, r.bs.PickKey(keymap.Enter))

	asked := r.dir.Asked()
	require.NotEmpty(t, asked)
	assert.Equal(t, directory.Query{CountryCode: "GB", Order: directory.OrderName, Limit: catalog.DefaultPageSize},
		asked[len(asked)-1])
}

// TestBrowsePickKey covers the keys of an open picker's menu:
//   - the list keys move the cursor.
//   - left and right open the pickers beside it, around the ends.
//   - enter on the row that says a list is loading takes nothing.
//   - other keys wait.
//   - esc closes the menu.
//   - the quit keys quit.
//   - enter on a new choice starts a query with it, and enter on the choice in use starts none.
func TestBrowsePickKey(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	r.bs.openMenu(filters.PickCodec)
	r.bs.PickKey(keymap.Down)
	assert.Equal(t, 1, r.bs.filters.Menu().Cursor)

	r.bs.PickKey(keymap.Up)
	assert.Equal(t, 0, r.bs.filters.Menu().Cursor)

	r.bs.PickKey(keymap.Right)
	assert.Equal(t, filters.PickSort, r.bs.filters.Menu().Kind)

	r.bs.PickKey(keymap.Right)
	assert.Equal(t, filters.PickTag, r.bs.filters.Menu().Kind, "right goes around to the first picker")

	r.bs.PickKey(keymap.Left)
	assert.Equal(t, filters.PickSort, r.bs.filters.Menu().Kind)

	r.bs.openMenu(filters.PickTag)
	r.bs.PickKey(keymap.Down)
	assert.Nil(t, r.bs.PickKey(keymap.Enter), "the loading row takes nothing")
	assert.True(t, r.bs.filters.Menu().Open)

	r.bs.PickKey("x")
	assert.True(t, r.bs.filters.Menu().Open, "other keys wait")

	r.bs.PickKey(keymap.Esc)
	assert.False(t, r.bs.filters.Menu().Open)

	cmd := r.bs.PickKey("q")
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())

	chosen := newBrowseRig(t)
	chosen.dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}}

	settle(t, chosen.bs, chosen.bs.openMenu(filters.PickTag))
	chosen.bs.PickKey(keymap.Down)

	cmd = chosen.bs.PickKey(keymap.Enter)
	require.NotNil(t, cmd)
	settle(t, chosen.bs, cmd)
	assert.False(t, chosen.bs.filters.Menu().Open)

	asked := chosen.dir.Asked()
	require.NotEmpty(t, asked)
	assert.Equal(t, "eclectic", asked[len(asked)-1].Tag)

	chosen.bs.openMenu(filters.PickTag)
	assert.Nil(t, chosen.bs.PickKey(keymap.Enter), "the tag in use asks nothing")
}
