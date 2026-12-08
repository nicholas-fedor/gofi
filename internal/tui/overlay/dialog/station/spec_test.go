// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// errSpec is the failure of a station call the spec tests make fail.
var errSpec = errors.New("database locked")

// TestSpecOpen covers the station asks: the Add station and Edit station dialogs and the question
// before a station is removed, none of them while gofi keeps no stations here, and any other
// message, which the spec leaves.
func TestSpecOpen(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{}
	spec := Spec(radio.NewStations())

	opened, _, ok := spec.Open(rt, ask.AddStationMsg{})
	require.True(t, ok)
	assert.IsType(t, &stationDialog{}, opened)

	opened, _, ok = spec.Open(rt, ask.EditStationMsg{Name: "FIP", URL: "https://fip.example/stream", Genre: "", Country: "FR"})
	require.True(t, ok)

	edited, isDialog := opened.(*stationDialog)
	require.True(t, isDialog)
	_, rows := drawnStation(t, edited)
	assert.Contains(t, strings.Join(rows, "\n"), "FIP", "the dialog edits the station asked for")

	opened, _, ok = spec.Open(rt, removeAskMsg{station: listedStation{Name: "FIP"}})
	require.True(t, ok)
	assert.IsType(t, &removeDialog{}, opened)

	opened, _, ok = Spec(nil).Open(rt, ask.AddStationMsg{})
	assert.True(t, ok)
	assert.Nil(t, opened, "no stations to add to")

	_, _, ok = spec.Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestSpecLand covers the outcomes of the station dialogs:
//   - an add, a save and a removal that went through tell of the change.
//   - a failed add or save is logged.
//   - a failed removal is logged, raises its toast and tells of the change.
//   - any other message is left.
func TestSpecLand(t *testing.T) {
	t.Parallel()

	land := Spec(nil).Land
	changed := ask.ChangedMsg{Kind: changes.KindStations}

	for _, done := range []tea.Msg{addedMsg{}, savedMsg{}, removedMsg{}} {
		cmd, ok := land(nil, done)
		require.True(t, ok, "%T", done)
		assert.Equal(t, changed, cmd(), "%T", done)
	}

	cmd, ok := land(nil, addedMsg{Err: errSpec})
	require.True(t, ok)
	assert.Equal(t, ask.LogMsg{Err: errSpec, Msg: "could not add the station"}, cmd())

	cmd, ok = land(nil, savedMsg{Err: errSpec})
	require.True(t, ok)
	assert.Equal(t, ask.LogMsg{Err: errSpec, Msg: "could not save the station"}, cmd())

	cmd, ok = land(nil, removedMsg{Err: errSpec, Name: "FIP"})
	require.True(t, ok)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)
	require.Len(t, batch, 3)
	assert.Equal(t, ask.LogMsg{Err: errSpec, Msg: "could not remove the station"}, batch[0]())
	failed, isToast := batch[1]().(ask.ToastMsg)
	require.True(t, isToast)
	assert.Equal(t, removeFailedTitle, failed.Title)
	assert.Equal(t, changed, batch[2]())

	_, ok = land(nil, tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestDialogGapsAreBlank covers each row the Add station dialog lists among its gaps being blank
// inside its border, as its spec opens it for the Radio view's ask.
//
// Leaving such a row out of a short area then loses nothing.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	opened, _, ok := Spec(radio.NewStations()).Open(
		&dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}, ask.AddStationMsg{},
	)
	require.True(t, ok)

	designtest.GapsBlank(t, "station", opened)
}
