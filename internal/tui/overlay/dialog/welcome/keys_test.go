// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestWelcomeServerButtons covers the server buttons and Radio asking for their dialogs, which
// open over the first run.
func TestWelcomeServerButtons(t *testing.T) {
	t.Parallel()

	r := newRig(t)

	for control, want := range map[Control]tea.Msg{
		Navidrome: ask.AddSourceMsg{Kind: accounts.KindSubsonic}, Radio: ask.AddStationMsg{},
		Jellyfin: ask.AddSourceMsg{Kind: accounts.KindJellyfin}, Plex: ask.AddSourceMsg{Kind: accounts.KindPlex},
	} {
		r.focusOn(t, control)

		cmd, closed := r.dialog.Key(keymap.Enter, "")
		assert.False(t, closed, "control %d", control)
		require.NotNil(t, cmd, "control %d", control)
		assert.Equal(t, want, cmd(), "control %d", control)
	}
}

// TestWelcomePaste covers a folder pasted into the field in focus, which counts again. A paste
// while a button has focus changes nothing.
func TestWelcomePaste(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	assert.NotNil(t, d.Paste("/sub"))
	assert.Equal(t, "~/Music/sub", d.folders[0].Text())

	r.focusOn(t, Skip)
	assert.Nil(t, d.Paste("/more"))
	assert.Equal(t, "~/Music/sub", d.folders[0].Text())
}
