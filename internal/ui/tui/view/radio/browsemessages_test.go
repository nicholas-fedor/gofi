// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

// TestRadioBrowseAdded covers the outcome of Browse's add. A station added loads the stations again
// and asks for a toast that names it. One the stations hold already asks for a toast that says
// so. Another failure asks for an error toast that carries it.
func TestRadioBrowseAdded(t *testing.T) {
	t.Parallel()

	s, _, editor := browsingRadio(t)

	cmd, ok := s.Key(keymap.Add, "")
	require.True(t, ok)
	assert.Equal(t, []tea.Msg{view.ToastMsg{
		Err: nil, Title: addedTitle, Body: designtest.BrowseStations()[0].Name, Kind: toast.Info,
	}}, settleView(t, s, cmd))
	assert.Len(t, editor.Added, 1)

	assert.Equal(t, []tea.Msg{view.ToastMsg{Err: nil, Title: caption.StationKept, Body: "FIP", Kind: toast.Info}},
		settleView(t, s, s.landAdded(&addedMsg{Err: stations.ErrExists, Name: "FIP"})))

	failed := settleView(t, s, s.landAdded(&addedMsg{Err: errRadio, Name: "FIP"}))
	require.Len(t, failed, 1)

	asked, ok := failed[0].(view.ToastMsg)
	require.True(t, ok)
	require.ErrorIs(t, asked.Err, errRadio)
	assert.Equal(t, toast.Error, asked.Kind)
	assert.Equal(t, addFailedTitle, asked.Title)

	assert.Nil(t, s.landAdded(&addedMsg{Err: context.Canceled, Name: "FIP"}), "a canceled add tells nothing")
}
