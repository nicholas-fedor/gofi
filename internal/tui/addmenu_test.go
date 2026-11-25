// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestAddMenuOpens covers what opens the add source menu and what a click does while it shows:
//   - the sidebar's add source row opens the Sources view with the menu over it, from another view
//     and from the Search view.
//   - the panel's button opens it.
//   - a click on an entry opens its flow.
//   - a click outside it closes it and goes no further.
//   - the mini layout opens no menu.
func TestAddMenuOpens(t *testing.T) {
	t.Parallel()

	rig := newMouseRig(t, 120, 36)
	rig.m.opts.SignIn = accounts.NewAccounts(t)

	pressAndLoad(t, rig.m, keyRune('/'))
	require.True(t, rig.m.view.panel.Cover().Search().Showing())

	rig.clickText(t, "+ "+caption.AddSourceLabel, fullTop)
	assert.Equal(t, panelview.TabSources, rig.m.view.panel.Tabs().Current(), "the sidebar's row opens the Sources view")
	assert.False(t, rig.m.view.panel.Cover().Search().Showing(), "the search closes")
	assert.True(t, viewsOf(t, rig.m).Sources.MenuOpen())

	focused := viewsOf(t, rig.m).Sources.Cursor()
	rig.clickText(t, "Credentials", fullTop)
	assert.False(t, viewsOf(t, rig.m).Sources.MenuOpen(), "a click outside closes the menu")
	assert.Equal(t, focused, viewsOf(t, rig.m).Sources.Cursor(), "the click goes no further")

	rig.clickText(t, " + "+caption.AddSourceLabel+" ", 0)
	require.True(t, viewsOf(t, rig.m).Sources.MenuOpen(), "the panel's button opens the menu")

	rig.clickText(t, "Navidrome / Subsonic", fullTop)
	assert.True(t, rig.m.view.dialogs.Opened(), "a click on an entry opens its flow")
	assert.Contains(t, rig.m.frame().Plain(), "╭─ Add Navidrome / Subsonic ─", "the flow is the entry's")
	assert.False(t, viewsOf(t, rig.m).Sources.MenuOpen())

	mini := newMouseRig(t, 60, 12)
	drain(t, mini.m, mini.m.view.panel.OpenAddMenu(mini.m.width, mini.m.height))
	assert.False(t, viewsOf(t, mini.m).Sources.MenuOpen(), "the mini layout has no Sources view to open it over")
}
