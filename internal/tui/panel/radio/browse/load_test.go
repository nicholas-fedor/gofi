// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse/filters"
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

	r.dir.TagList = []directory.Count{{Name: "jazz", Code: "", Stations: 900}}

	list := r.bs.openMenu(filters.PickTag)
	require.NotNil(t, list)

	cmd, ok = r.bs.Update(list())
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, []filters.Choice{
		{Name: "any", Value: "", Count: 0, Note: false}, {Name: "jazz", Value: "jazz", Count: 900, Note: false},
	}, r.bs.filters.Choices(filters.PickTag))
}

// TestStationBrowseLand covers a page of an older query being dropped, and a failed page stopping
// the list asking for more.
func TestStationBrowseLand(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	assert.Nil(t, r.bs.land(&pageMsg{
		Err: nil, Key: "", Page: catalog.Page[directory.Station]{}, Index: 1, Gen: r.bs.gen - 1,
	}), "an older query's page")

	length, _ := r.bs.results.Length()
	assert.Equal(t, 100, length)

	_ = r.bs.restart()

	assert.Nil(t, r.bs.land(&pageMsg{
		Err: errDirectory, Key: "", Page: catalog.Page[directory.Station]{}, Index: 0, Gen: r.bs.gen,
		Run: r.bs.results.Run(),
	}))
	require.ErrorIs(t, r.bs.results.Err(), errDirectory)
	assert.Nil(t, r.bs.move(keymap.Down), "a failed listing asks nothing more")
}

// TestLandAdded covers what the outcome of Browse's add requests.
//
// For a station added, it requests that the views that list the stations list them again, and a
// toast with the station's name. For a station the user keeps already, it requests a toast that
// says so. For another failure it requests an error toast with the error, and for a canceled add it
// requests nothing.
func TestLandAdded(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []tea.Msg{
		ask.ChangedMsg{Kind: changes.KindStations},
		ask.ToastMsg{Err: nil, Title: addedTitle, Body: "FIP", Kind: ask.Info},
	}, asks(landAdded(&addedMsg{Err: nil, Name: "FIP"})))

	assert.Equal(t, []tea.Msg{ask.ToastMsg{Err: nil, Title: caption.StationKept, Body: "FIP", Kind: ask.Info}},
		asks(landAdded(&addedMsg{Err: stations.ErrExists, Name: "FIP"})))

	failed := asks(landAdded(&addedMsg{Err: errRadio, Name: "FIP"}))
	require.Len(t, failed, 1)

	asked, ok := failed[0].(ask.ToastMsg)
	require.True(t, ok)
	require.ErrorIs(t, asked.Err, errRadio)
	assert.Equal(t, ask.Error, asked.Kind)
	assert.Equal(t, addFailedTitle, asked.Title)

	assert.Nil(t, landAdded(&addedMsg{Err: context.Canceled, Name: "FIP"}), "a canceled add tells nothing")
}
