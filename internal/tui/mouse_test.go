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

	off := newMouseRig(t, 120, 36)
	off.m.opts.Mouse = false

	drain(t, off.m, send(off.m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	assert.Nil(t, off.m.drawn, "with the mouse off and no sixel, the update draws no frame")
	assert.Equal(t, off.m.frame().Render(), off.m.View().Content)
}
