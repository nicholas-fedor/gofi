// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package specs

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// listHost returns a host in a 120x36 window over the specs List returns for the dependencies
// passed in, whose themes are the built-in ones.
//
// Parameters:
//   - t: the test.
//   - deps: what the dialogs open over.
//
// Returns:
//   - *dialog.Host: the host.
func listHost(t *testing.T, deps *Deps) *dialog.Host {
	t.Helper()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	deps.Themes = func() []*theme.Theme { return builtin }

	return dialog.NewHost(&dialog.HostDeps{
		Runtime: &dialog.Runtime{Ctx: t.Context(), Run: ask.Under(t.Context()), Now: nil}, Toasts: nil,
		Specs: func() []dialog.Spec { return List(deps) }, CloseSettings: func() {}, Repaint: func() {},
	})
}

// TestDialogAsk covers the dialog specs taking only the asks they answer, and leaving any other
// message to the other parts.
func TestDialogAsk(t *testing.T) {
	t.Parallel()

	host := listHost(t, &Deps{})

	cmd, ok := host.Ask(tea.KeyPressMsg{}, 120, 36)
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, host.Opened())
}

// TestDialogLandLeavesOtherMessages covers the dialogs' outcomes leaving a message that is no
// outcome to the other parts.
func TestDialogLandLeavesOtherMessages(t *testing.T) {
	t.Parallel()

	host := listHost(t, &Deps{})

	_, ok := host.LandSpecs(live.StateMsg{})
	assert.False(t, ok)
}

// TestWelcomeAskWithoutSetup covers the ask for the first run being taken by a TUI with nothing to
// keep what it picks with, which opens nothing.
func TestWelcomeAskWithoutSetup(t *testing.T) {
	t.Parallel()

	host := listHost(t, &Deps{Setup: nil})

	cmd, asked := host.Ask(ask.WelcomeMsg{}, 120, 36)
	assert.True(t, asked)
	assert.Nil(t, cmd)
	assert.False(t, host.BeneathOpen())
}
