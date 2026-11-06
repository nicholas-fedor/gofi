// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
)

// TestStationRemoveFailure covers a removal the editor refuses: the error toast names the failure
// and the stations load again.
func TestStationRemoveFailure(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	r.editor.RemoveErr = errEditor

	cmd, ok := r.m.stationOutcome(stationdialog.RemovedMsg{Err: errEditor, Name: "FIP"})
	require.True(t, ok)
	assert.NotNil(t, cmd)

	// The toast's timer is left unrun, so the toast stays.
	require.NotEmpty(t, r.m.view.toasts.Shown())
	assert.Equal(t, toastRemoveTitle, r.m.view.toasts.Shown()[0].Title)
}

// TestStationOutcome covers the outcomes of the station dialogs the model takes whatever dialog
// shows. A failed save is logged and changes nothing. A save and an import load the stations again.
// The test also covers an import that added nothing and a message that is none of them.
func TestStationOutcome(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)

	cmd, ok := r.m.stationOutcome(stationdialog.SavedMsg{Err: errEditor, Owner: nil, Gen: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	cmd, ok = r.m.stationOutcome(stationdialog.SavedMsg{Err: nil, Owner: nil, Gen: 0})
	assert.True(t, ok)
	assert.NotNil(t, cmd)

	cmd, ok = r.m.stationOutcome(stationimport.ImportedMsg{Err: nil, Owner: nil, Tally: stations.Tally{Added: 4}, Gen: 0})
	assert.True(t, ok)
	assert.NotNil(t, cmd)
	require.NotEmpty(t, r.m.view.toasts.Shown())
	assert.Equal(t, toastImportedTitle, r.m.view.toasts.Shown()[len(r.m.view.toasts.Shown())-1].Title)
	assert.Equal(t, "4 stations added", r.m.view.toasts.Shown()[len(r.m.view.toasts.Shown())-1].Body)

	cmd, ok = r.m.stationOutcome(stationimport.ImportedMsg{Err: errEditor, Owner: nil, Tally: stations.Tally{}, Gen: 0})
	assert.True(t, ok)
	assert.Nil(t, cmd, "an import that added nothing lists nothing again")

	_, ok = r.m.stationOutcome(live.StateMsg{})
	assert.False(t, ok)
}
