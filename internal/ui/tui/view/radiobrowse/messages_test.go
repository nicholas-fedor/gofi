// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestStationBrowseUpdate covers the messages Update takes in and leaves:
//   - the messages Browse leaves for others.
//   - a pause that follows an edit of no change.
//   - a list a picker offers landing.
func TestStationBrowseUpdate(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)

	_, ok := r.bs.Update(failMsg{err: nil})
	assert.False(t, ok)

	cmd, ok := r.bs.Update(tickMsg{typed: r.bs.typed})
	assert.True(t, ok)
	assert.Nil(t, cmd, "a pause with the search unchanged asks nothing")

	cmd, ok = r.bs.Update(listMsg{
		err: nil, counts: []directory.Count{{Name: "jazz", Code: "", Stations: 900}}, kind: PickTag,
	})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, []choice{anyChoice(), {name: "jazz", value: "jazz", count: 900, note: false}},
		r.bs.choices(PickTag))
}

// TestStationBrowseLand covers a page of an older query being dropped, and a failed page
// stopping the list asking for more.
func TestStationBrowseLand(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	assert.Nil(t, r.bs.land(&pageMsg{
		Err: nil, Key: "", Page: media.Page[directory.Station]{}, Index: 1, Gen: r.bs.gen - 1,
	}), "an older query's page")

	length, _ := r.bs.results.Length()
	assert.Equal(t, 100, length)

	_ = r.bs.restart()

	assert.Nil(t, r.bs.land(&pageMsg{
		Err: errDirectory, Key: "", Page: media.Page[directory.Station]{}, Index: 0, Gen: r.bs.gen,
	}))
	require.ErrorIs(t, r.bs.results.Err(), errDirectory)
	assert.Nil(t, r.bs.move(keymap.Down), "a failed listing asks nothing more")
}
