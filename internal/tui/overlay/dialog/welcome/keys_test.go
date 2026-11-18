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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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

// TestWelcomeTheme covers the theme picker painting the screen with the family after the picked
// one on right or enter. Left paints with the one before, round the families. The appearances
// pick themselves.
func TestWelcomeTheme(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.focusOn(t, Theme)

	r.dialog.Key(keymap.Right, "")
	r.dialog.Key(keymap.Left, "")
	r.dialog.Key(keymap.Left, "")
	r.dialog.Key(keymap.Enter, "")

	families := theme.Families()
	last := families[len(families)-1].ID

	assert.Equal(t, []string{"catppuccin/auto", "gofi/auto", last + "/auto", "gofi/auto"}, r.applied)

	r.focusOn(t, Light)
	r.dialog.Key(keymap.Enter, "")
	r.focusOn(t, Dark)
	r.dialog.Key(keymap.Enter, "")
	r.focusOn(t, Auto)
	r.dialog.Key(keymap.Enter, "")

	assert.Equal(t, []string{"gofi/light", "gofi/dark", "gofi/auto"}, r.applied[4:])
	assert.Equal(t, theme.ModeAuto, r.dialog.appearanceOf(Skip), "a control the row does not hold keeps the picked appearance")
}

// TestWelcomeThemeFromSingle covers a kept theme that names one theme rather than a family: the
// picker moves on from the family the theme belongs to.
func TestWelcomeThemeFromSingle(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	r.dialog.pick = theme.Pick{Name: "catppuccin-latte", Mode: theme.ModeLight}
	r.focusOn(t, Theme)

	r.dialog.Key(keymap.Right, "")
	assert.Equal(t, []string{"tokyo-night/light"}, r.applied)
}
