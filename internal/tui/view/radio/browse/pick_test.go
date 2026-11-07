// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestStationBrowsePickerLists covers a picker's list:
//   - loading while it is on its way.
//   - asked for once and kept.
//   - a country without a code left out.
//   - a failed list asked for again when the picker opens again.
func TestStationBrowsePickerLists(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.ListErr = errDirectory

	cmd := r.bs.openPicker(PickCountry)
	require.NotNil(t, cmd)
	assert.Equal(t, listLoadingCopy, r.bs.choices(PickCountry)[1].name)

	settle(t, r.bs, cmd)
	assert.Equal(t, listFailedCopy, r.bs.choices(PickCountry)[1].name)

	r.dir.ListErr = nil
	r.dir.CountryList = []directory.Count{
		{Name: "France", Code: "FR", Stations: 2000}, {Name: "Nowhere", Code: "", Stations: 3},
	}

	settle(t, r.bs, r.bs.openPicker(PickCountry))
	assert.Equal(t, []choice{
		{name: anyCopy, value: "", count: 0, note: false}, {name: "France", value: "FR", count: 2000, note: false},
	}, r.bs.choices(PickCountry))

	assert.Nil(t, r.bs.openPicker(PickCountry), "a list that loaded is kept")
	assert.Nil(t, r.bs.openPicker(PickCodec), "the codecs need no list")
	assert.Equal(t, 2, r.dir.Lists())

	for _, kind := range []Picker{PickTag, PickLanguage} {
		settle(t, r.bs, r.bs.openPicker(kind))
	}

	assert.Equal(t, 4, r.dir.Lists())
}

// TestStationBrowsePickerKeys covers a picker's menu:
//   - the cursor opens on the choice in use.
//   - the list keys move it.
//   - left and right open the pickers beside it, around the ends.
//   - the row that says a list is loading takes nothing.
//   - esc closes the menu.
//   - the quit keys quit.
func TestStationBrowsePickerKeys(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	r.bs.filters.codec = "OGG"
	r.bs.openPicker(PickCodec)
	assert.Equal(t, 4, r.bs.picker.cursor, "the menu opens on OGG")

	r.bs.PickKey(keymap.Up)
	assert.Equal(t, 3, r.bs.picker.cursor)

	r.bs.PickKey(keymap.Right)
	assert.Equal(t, PickSort, r.bs.picker.kind)

	r.bs.PickKey(keymap.Right)
	assert.Equal(t, PickTag, r.bs.picker.kind, "right goes around to the first picker")

	r.bs.PickKey(keymap.Left)
	assert.Equal(t, PickSort, r.bs.picker.kind)

	r.bs.openPicker(PickTag)
	r.bs.PickKey(keymap.Down)
	assert.Nil(t, r.bs.PickKey(keymap.Enter), "the loading row takes nothing")
	assert.True(t, r.bs.picker.open)

	r.bs.PickKey("x")
	assert.True(t, r.bs.picker.open, "other keys wait")

	r.bs.PickKey(keymap.Esc)
	assert.False(t, r.bs.picker.open)

	cmd := r.bs.PickKey("q")
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

// TestStationBrowseChoose covers a choice that changes a filter starting a new query that asks
// for it, and a choice of the filter in use asking nothing.
func TestStationBrowseChoose(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}}

	settle(t, r.bs, r.bs.openPicker(PickTag))
	r.bs.PickKey(keymap.Down)

	cmd := r.bs.PickKey(keymap.Enter)
	require.NotNil(t, cmd)
	settle(t, r.bs, cmd)

	assert.Equal(t, "eclectic", r.bs.filters.tag)
	assert.False(t, r.bs.picker.open)

	asked := r.dir.Asked()
	require.NotEmpty(t, asked)
	assert.Equal(t, "eclectic", asked[len(asked)-1].Tag)

	r.bs.openPicker(PickTag)
	assert.Equal(t, 1, r.bs.picker.cursor, "the menu opens on the tag in use")
	assert.Nil(t, r.bs.PickKey(keymap.Enter), "the tag in use asks nothing")

	r.bs.openPicker(PickLanguage)
	r.bs.picker.cursor = 9
	assert.Nil(t, r.bs.choose(), "a cursor past the choices takes nothing")
}
