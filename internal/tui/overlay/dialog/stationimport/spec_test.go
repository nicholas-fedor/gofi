// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestSpec covers the import's ask, which opens nothing while gofi keeps no stations here, and its
// outcome:
//   - the stations it added tell of the change with a toast that counts them.
//   - a failure is logged.
//   - an import that added nothing starts nothing more.
func TestSpec(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{}
	spec := Spec(radio.NewStations())

	opened, _, ok := spec.Open(rt, ask.ImportStationsMsg{Known: nil})
	require.True(t, ok)
	assert.IsType(t, &importDialog{}, opened)

	opened, _, ok = Spec(nil).Open(rt, ask.ImportStationsMsg{Known: nil})
	assert.True(t, ok)
	assert.Nil(t, opened)

	_, _, ok = spec.Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)

	cmd, ok := spec.Land(nil, importedMsg{Err: nil, Owner: nil, Tally: stations.Tally{Added: 4}, Gen: 0})
	require.True(t, ok)

	batch, isBatch := cmd().(tea.BatchMsg)
	require.True(t, isBatch)

	var asked []tea.Msg

	for _, each := range batch {
		if each != nil {
			asked = append(asked, each())
		}
	}

	assert.Equal(t, []tea.Msg{
		ask.ChangedMsg{Kind: changes.KindStations},
		ask.ToastMsg{Err: nil, Title: importedTitle, Body: "4 stations added", Kind: ask.Info},
	}, asked)

	failed := errors.New("unreadable playlist")

	cmd, ok = spec.Land(nil, importedMsg{Err: failed, Owner: nil, Tally: stations.Tally{}, Gen: 0})
	require.True(t, ok)
	assert.Equal(t, ask.LogMsg{Err: failed, Msg: "could not import the stations"}, cmd())

	_, ok = spec.Land(nil, tea.KeyPressMsg{})
	assert.False(t, ok)
}
