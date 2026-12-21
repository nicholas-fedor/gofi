// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dialog_test

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// What the dialog tests draw and find on the frame.
const (
	// welcomeStartCopy is the Welcome dialog's Start button, which its last rows show.
	welcomeStartCopy = "Start ▸"
	// appearanceRow is the Welcome dialog's choice of appearance.
	appearanceRow = "Auto   Dark   Light"
	// darkCol is how many cells into the appearance row Dark starts.
	darkCol = 7
	// lightCol is how many cells into the appearance row Light starts.
	lightCol = 14
)

// TestDialogArea covers where the dialogs show in the full and compact layouts.
//
// In the full layout they cover every row above the six rows of the Now playing panel. In the
// compact layout they show inside the main panel's border, below the header and the tab strip.
func TestDialogArea(t *testing.T) {
	t.Parallel()

	assert.Equal(t, layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, dialog.Area(120, 36))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15}, dialog.Area(80, 24))
	assert.Equal(t, layout.Rect{Col: 1, Row: 3, Width: 198, Height: 18}, dialog.Area(200, 27), "a compact layout's panel")
}

// TestFittedDialogTakesClicks covers the clicks on a dialog fitted to the compact panel.
//
// Its controls take clicks where they show inside the panel once rows are left out. Over a kept
// light appearance, Dark picks the dark appearance, and Skip closes the first run.
func TestFittedDialogTakesClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fr := newFlowRig(t, nil, true, nil, withSettings(t, map[string]string{
			settings.MouseKey: "true", settings.AppearanceKey: theme.ModeLight,
		}))
		fr.Size(80, 24)

		inside := dialog.Area(80, 24)

		for _, control := range []string{appearanceRow, "Skip", welcomeStartCopy} {
			_, row := fr.Cell(control)
			assert.True(t, row >= inside.Row && row < inside.Row+inside.Height, "%s at row %d", control, row)
		}

		require.Equal(t, theme.ModeLight, pickedAppearance(t, fr.Rig), "the kept appearance is picked")

		col, row := fr.Cell(appearanceRow)
		fr.Click(col+darkCol, row)
		assert.Equal(t, theme.ModeDark, pickedAppearance(t, fr.Rig))

		fr.Click(fr.Cell("Skip"))
		assert.NotContains(t, fr.Frame(), welcomeTitle, "Skip closed the first run")
	})
}

// pickedAppearance returns the appearance the Welcome dialog's appearance row shows picked.
//
// The picked one of Auto, Dark, and Light is the one whose first cell shows in another style than
// the others'.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the appearance, which is auto, dark, or light.
func pickedAppearance(t *testing.T, r *rig.Rig) string {
	t.Helper()

	col, row := r.Cell(appearanceRow)
	styled := r.Rows()[row]
	paints := map[string][]string{}

	for mode, at := range map[string]int{theme.ModeAuto: 0, theme.ModeDark: darkCol, theme.ModeLight: lightCol} {
		paint := designtest.CellStyle(t, styled, col+at)
		paints[paint] = append(paints[paint], mode)
	}

	for _, modes := range paints {
		if len(modes) == 1 && len(paints) > 1 {
			return modes[0]
		}
	}

	require.Failf(t, "no appearance picked", "%v", paints)

	return ""
}
