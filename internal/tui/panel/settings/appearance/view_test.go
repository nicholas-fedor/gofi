// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package appearance

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestSettingsScroll covers the theme list keeping the cursor in view without blank rows below
// the last theme when the panel grows.
func TestSettingsScroll(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	last := len(builtin) - 1
	rig := newSettingsRig(t, builtin, theme.Pick{Name: "one", Mode: theme.ModeLight})
	rig.state.Resize(layout.Rect{Col: 0, Row: 0, Width: panelWidth, Height: 17})
	require.Equal(t, last, rig.state.list.Cursor, "One Light is the last theme")
	require.Equal(t, last-3+1, rig.state.list.Offset)

	pal := designtest.Palette(t)
	cv := canvas.New(panelWidth, panelHeight, pal.Base)
	rig.state.Draw(cv, &layout.Rect{Col: 21, Row: 1, Width: 73, Height: 27}, FocusSection, pal)

	lines := strings.Split(cv.Plain(), "\n")

	assert.Contains(t, lines[7], builtin[last-themeListRows+1].Name, "the first of the last nine themes")
	assert.Contains(t, lines[7+themeListRows-1], "One Light")
	assert.Contains(t, lines[7+themeListRows], "───")
}
