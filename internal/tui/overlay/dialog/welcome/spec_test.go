// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestSpec covers the first run's ask: the Welcome dialog with the count of its folder, no dialog
// while gofi has no setup of the folders, and any other message, which the spec leaves.
func TestSpec(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	deps := r.dialog.deps
	spec := Spec(&deps)

	opened, cmd, ok := spec.Open(r.dialog.rt, ask.WelcomeMsg{})
	require.True(t, ok)
	assert.IsType(t, &Dialog{}, opened)
	require.NotNil(t, cmd, "the folder is counted as the dialog opens")
	assert.Equal(t, countedMsg{err: nil, files: boardFiles, gen: 0, missing: false}, cmd())

	deps.Setup = nil
	opened, cmd, ok = Spec(&deps).Open(r.dialog.rt, ask.WelcomeMsg{})
	assert.True(t, ok)
	assert.Nil(t, opened, "nothing keeps the folders")
	assert.Nil(t, cmd)

	_, _, ok = spec.Open(r.dialog.rt, ask.AddStationMsg{})
	assert.False(t, ok)
}

// TestSpecLand covers the spec logging a dismissal that was not recorded, taking one that was,
// and leaving any other message.
func TestSpecLand(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	spec := Spec(&r.dialog.deps)

	cmd, ok := spec.Land(r.dialog.rt, dismissedMsg{err: errFake})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.LogMsg{Err: errFake, Msg: dismissFailedCopy}, cmd())

	cmd, ok = spec.Land(r.dialog.rt, dismissedMsg{err: nil})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = spec.Land(r.dialog.rt, tea.FocusMsg{})
	assert.False(t, ok)
}
