// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// TestWelcomeTheme covers the theme picker painting the screen with the family after the
// picked one on right or enter, and the one before on left, round the families, and the
// appearances picking themselves.
func TestWelcomeTheme(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.focusOn(t, welcomeTheme)

	rig.state.key(keymap.Right, "")
	rig.state.key(keymap.Left, "")
	rig.state.key(keymap.Left, "")
	rig.state.key(keymap.Enter, "")

	families := theme.Families()
	last := families[len(families)-1].ID

	assert.Equal(t, []string{"catppuccin/auto", "gofi/auto", last + "/auto", "gofi/auto"}, rig.applied)

	rig.focusOn(t, welcomeLight)
	rig.state.key(keymap.Enter, "")
	rig.focusOn(t, welcomeDark)
	rig.state.key(keymap.Enter, "")
	rig.focusOn(t, welcomeAuto)
	rig.state.key(keymap.Enter, "")

	assert.Equal(t, []string{"gofi/light", "gofi/dark", "gofi/auto"}, rig.applied[4:])
	assert.Equal(t, appearanceAuto, appearanceOf(welcomeSkip))
}

// TestWelcomeThemeFromSingle covers a kept theme that names one theme rather than a family: the
// picker moves on from the family the theme belongs to.
func TestWelcomeThemeFromSingle(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	rig.state.pick = themePick{name: "catppuccin-latte", mode: appearanceLight}
	rig.focusOn(t, welcomeTheme)

	rig.state.key(keymap.Right, "")
	assert.Equal(t, []string{"tokyo-night/light"}, rig.applied)
}
