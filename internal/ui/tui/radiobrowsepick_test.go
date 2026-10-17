// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestStationBrowsePickerLists covers a picker's list: loading while it is on its way, asked for
// once and kept, a country without a code left out, and a failed list asked for again when the
// picker opens again.
func TestStationBrowsePickerLists(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.listErr = errDirectory

	cmd := r.bs.openPicker(pickCountry)
	require.NotNil(t, cmd)
	assert.Equal(t, listLoadingCopy, r.bs.choices(pickCountry)[1].name)

	settle(t, r.bs, cmd)
	assert.Equal(t, listFailedCopy, r.bs.choices(pickCountry)[1].name)

	r.dir.listErr = nil
	r.dir.countries = []browser.Count{
		{Name: "France", Code: "FR", Stations: 2000}, {Name: "Nowhere", Code: "", Stations: 3},
	}

	settle(t, r.bs, r.bs.openPicker(pickCountry))
	assert.Equal(t, []browseChoice{
		{name: anyCopy, value: "", count: 0, note: false}, {name: "France", value: "FR", count: 2000, note: false},
	}, r.bs.choices(pickCountry))

	assert.Nil(t, r.bs.openPicker(pickCountry), "a list that loaded is kept")
	assert.Nil(t, r.bs.openPicker(pickCodec), "the codecs need no list")
	assert.Equal(t, 2, r.dir.lists)

	for _, kind := range []pickKind{pickTag, pickLanguage} {
		settle(t, r.bs, r.bs.openPicker(kind))
	}

	assert.Equal(t, 4, r.dir.lists)
}

// TestStationBrowsePickerKeys covers a picker's menu: the cursor opening on the choice in use,
// the list keys moving it, left and right opening the pickers beside it around the ends, the
// row that says a list is loading taking nothing, esc closing the menu, and the quit keys
// quitting.
func TestStationBrowsePickerKeys(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	r.bs.filters.codec = "OGG"
	r.bs.openPicker(pickCodec)
	assert.Equal(t, 4, r.bs.picker.cursor, "the menu opens on OGG")

	r.bs.pickKey(keymap.Up)
	assert.Equal(t, 3, r.bs.picker.cursor)

	r.bs.pickKey(keymap.Right)
	assert.Equal(t, pickSort, r.bs.picker.kind)

	r.bs.pickKey(keymap.Right)
	assert.Equal(t, pickTag, r.bs.picker.kind, "right goes around to the first picker")

	r.bs.pickKey(keymap.Left)
	assert.Equal(t, pickSort, r.bs.picker.kind)

	r.bs.openPicker(pickTag)
	r.bs.pickKey(keymap.Down)
	assert.Nil(t, r.bs.pickKey(keymap.Enter), "the loading row takes nothing")
	assert.True(t, r.bs.picker.open)

	r.bs.pickKey("x")
	assert.True(t, r.bs.picker.open, "other keys wait")

	r.bs.pickKey(keymap.Esc)
	assert.False(t, r.bs.picker.open)

	cmd := r.bs.pickKey("q")
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

// TestStationBrowseChoose covers a choice that changes a filter starting a new query that asks
// for it, and a choice of the filter in use asking nothing.
func TestStationBrowseChoose(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	r.dir.tags = []browser.Count{{Name: "eclectic", Code: "", Stations: 1523}}

	settle(t, r.bs, r.bs.openPicker(pickTag))
	r.bs.pickKey(keymap.Down)

	cmd := r.bs.pickKey(keymap.Enter)
	require.NotNil(t, cmd)
	settle(t, r.bs, cmd)

	assert.Equal(t, "eclectic", r.bs.filters.tag)
	assert.False(t, r.bs.picker.open)

	asked := r.dir.asked()
	require.NotEmpty(t, asked)
	assert.Equal(t, "eclectic", asked[len(asked)-1].Tag)

	r.bs.openPicker(pickTag)
	assert.Equal(t, 1, r.bs.picker.cursor, "the menu opens on the tag in use")
	assert.Nil(t, r.bs.pickKey(keymap.Enter), "the tag in use asks nothing")

	r.bs.openPicker(pickLanguage)
	r.bs.picker.cursor = 9
	assert.Nil(t, r.bs.choose(), "a cursor past the choices takes nothing")
}
