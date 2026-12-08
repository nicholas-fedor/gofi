// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package filters

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// errDirectory is the error of a directory that does not answer.
var errDirectory = errors.New("no radio-browser server answered")

// newState returns the filter row over a directory with no lists, whose requests run at once.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the filter row.
//   - *radio.Directory: the directory, which records the lists asked for.
func newState(t *testing.T) (*State, *radio.Directory) {
	t.Helper()

	dir := radio.NewDirectory(nil)

	return New(dir, designtest.Run(t)), dir
}

// settle runs the request for a picker's list and gives the filter row the list it delivers.
//
// Parameters:
//   - t: the test.
//   - st: the filter row.
//   - cmd: the request, or nil.
func settle(t *testing.T, st *State, cmd tea.Cmd) {
	t.Helper()

	if cmd == nil {
		return
	}

	msg, ok := cmd().(ListMsg)
	require.True(t, ok, "a picker's list")

	st.Land(&msg)
}

// TestStationBrowsePickerLists covers a picker's list:
//   - loading until it arrives.
//   - asked for once and kept.
//   - a country without a code left out.
//   - a failed list asked for again when the picker opens again.
func TestStationBrowsePickerLists(t *testing.T) {
	t.Parallel()

	st, dir := newState(t)
	dir.ListErr = errDirectory

	cmd := st.Open(PickCountry)
	require.NotNil(t, cmd)
	assert.Equal(t, listLoadingCopy, st.Choices(PickCountry)[1].Name)

	settle(t, st, cmd)
	assert.Equal(t, listFailedCopy, st.Choices(PickCountry)[1].Name)

	dir.ListErr = nil
	dir.CountryList = []directory.Count{
		{Name: "France", Code: "FR", Stations: 2000}, {Name: "Nowhere", Code: "", Stations: 3},
	}

	settle(t, st, st.Open(PickCountry))
	assert.Equal(t, []Choice{
		{Name: anyCopy, Value: "", Count: 0, Note: false}, {Name: "France", Value: "FR", Count: 2000, Note: false},
	}, st.Choices(PickCountry))

	assert.Nil(t, st.Open(PickCountry), "a list that loaded is kept")
	assert.Nil(t, st.Open(PickCodec), "the codecs need no list")
	assert.Equal(t, 2, dir.Lists())

	for _, kind := range []Picker{PickTag, PickLanguage} {
		settle(t, st, st.Open(kind))
	}

	assert.Equal(t, 4, dir.Lists())
}

// TestStationBrowsePickerKeys covers what a picker's menu does for its keys:
//   - the cursor opens on the choice in use.
//   - the list keys move the cursor, and it can be put on an entry.
//   - the pickers beside it open, around the ends.
//   - the row that says a list is loading takes nothing and leaves the menu open.
//   - the menu closes.
func TestStationBrowsePickerKeys(t *testing.T) {
	t.Parallel()

	st, _ := newState(t)

	st.filters.codec = "OGG"
	st.Open(PickCodec)
	assert.Equal(t, PickerMenu{Kind: PickCodec, Cursor: 4, Open: true}, st.Menu(), "the menu opens on OGG")

	st.Move(keymap.Up)
	assert.Equal(t, 3, st.Menu().Cursor)

	st.Open(st.Menu().Kind.Step(1))
	assert.Equal(t, PickSort, st.Menu().Kind)

	st.Open(st.Menu().Kind.Step(1))
	assert.Equal(t, PickTag, st.Menu().Kind, "the next picker goes around to the first")

	st.Open(st.Menu().Kind.Step(-1))
	assert.Equal(t, PickSort, st.Menu().Kind)

	st.Open(PickTag)
	st.Point(1)
	assert.False(t, st.Choose(), "the loading row takes nothing")
	assert.True(t, st.Menu().Open)

	st.Close()
	assert.False(t, st.Menu().Open)
}

// TestStationBrowseChoose covers a choice that changes a filter, and a choice of the filter in use
// changing nothing.
func TestStationBrowseChoose(t *testing.T) {
	t.Parallel()

	st, dir := newState(t)
	dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}}

	settle(t, st, st.Open(PickTag))
	st.Point(1)

	assert.True(t, st.Choose(), "a new tag changes the filters")
	assert.Equal(t, "eclectic", st.Filters().tag)
	assert.Equal(t, "eclectic", st.Filters().Query("", 0, 1).Tag)
	assert.False(t, st.Menu().Open)

	st.Open(PickTag)
	assert.Equal(t, 1, st.Menu().Cursor, "the menu opens on the tag in use")
	assert.False(t, st.Choose(), "the tag in use changes nothing")

	st.Open(PickLanguage)
	st.Point(9)
	assert.False(t, st.Choose(), "a cursor past the choices takes nothing")
}
