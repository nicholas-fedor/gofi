// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestViewKeepsFrame covers View rendering the frame the last update drew to keep its zones, which
// matches drawing it again. View draws a frame of its own when the update drew none. A model that
// opens again draws its first frame anew.
func TestViewKeepsFrame(t *testing.T) {
	t.Parallel()

	on := newMouseRig(t, 120, 36)
	require.NotNil(t, on.m.drawn, "the update kept the frame it drew")
	assert.Equal(t, on.m.frame().Render(), on.m.View().Content)

	on.m.Init()
	assert.Nil(t, on.m.drawn, "a model that opens again draws anew")
	assert.Equal(t, on.m.frame().Render(), on.m.View().Content)

	// The model takes the mouse as it is built, so a model with the mouse off builds its mouse anew.
	off := newMouseRig(t, 120, 36)
	off.m.opts.Mouse = false
	off.m.mouse = off.m.newMouse()
	require.False(t, off.m.mouse.On())

	drain(t, off.m, send(off.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	assert.Nil(t, off.m.drawn, "with the mouse off and no sixel, the update draws no frame")
	assert.Equal(t, off.m.frame().Render(), off.m.View().Content)
	assert.Equal(t, tea.MouseModeNone, off.m.View().MouseMode, "the view leaves the mouse to the terminal")
}

// TestReattachForgetsClick covers a click before a reattach and one on the same row 100 ms after
// it. They do not pair as a double-click, so the second only selects the row, as the first did.
// Without the reattach, the same two clicks open the album.
func TestReattachForgetsClick(t *testing.T) {
	t.Parallel()

	// clicks clicks Moon Safari, does between, and clicks the row again 100 ms after the first
	// click. It returns the path to the open view.
	clicks := func(between func(m *Model)) []string {
		r := newMouseRig(t, 120, 36)
		col, row := r.cellOf(t, "Moon Safari", 0)

		r.click(t, col, row)
		require.Equal(t, []string{"Albums"}, r.m.view.panel.Crumbs(), "a click selects the row")

		between(r.m)
		drain(t, r.m, send(r.m, tea.WindowSizeMsg{Width: 120, Height: 36}))

		r.clock.now = r.clock.now.Add(clickQuick)
		r.press(t, col, row)

		return r.m.view.panel.Crumbs()
	}

	reattach := func(m *Model) { hostedModel{Model: m, states: nil}.Reattach() }
	stay := func(*Model) {}

	assert.Equal(t, []string{"Albums"}, clicks(reattach), "the click after the reattach only selects")
	assert.NotEqual(t, []string{"Albums"}, clicks(stay), "the same clicks without it open the album")
}
