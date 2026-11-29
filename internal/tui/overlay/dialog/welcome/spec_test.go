// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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
	assert.IsType(t, &firstRun{}, opened)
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

// TestDepsFor covers the first run keeping its dismissal and its theme in the settings it is given.
//
// Without settings it keeps them for the session only, and holds no settings at all rather than
// nil ones.
func TestDepsFor(t *testing.T) {
	t.Parallel()

	keep := func(theme.Pick) tea.Cmd { return nil }
	base := Deps{
		Setup: nil, Settings: nil, Apply: nil, Resolve: nil, KeepTheme: keep, Kept: nil, Folder: "/srv/music",
	}

	alone := DepsFor(base, nil, keep)
	assert.Nil(t, alone.Settings, "a nil store reaches the dialog as no store")
	assert.Nil(t, alone.KeepTheme)
	assert.Equal(t, "/srv/music", alone.Folder)

	kept := &settings.Settings{}
	stored := DepsFor(base, kept, keep)
	assert.Same(t, kept, stored.Settings)
	assert.NotNil(t, stored.KeepTheme)
	assert.Equal(t, "/srv/music", stored.Folder)
}
