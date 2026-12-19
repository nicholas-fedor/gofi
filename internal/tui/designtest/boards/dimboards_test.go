// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDialogDims covers the screen behind an open dialog: it dims, as the dialog boards draw it,
// while the dialog keeps its colors. The theme editor leaves the screen as it is, since it
// previews its draft theme there.
func TestDialogDims(t *testing.T) {
	t.Parallel()

	th := designtest.Palette(t).Theme
	dim := th.Color(theme.TextDim)

	synctest.Test(t, func(t *testing.T) {
		cv := buildOf(t, "tracks-120x36-details")(t, "tracks-120x36-details", 120, 36).Screen().Frame()
		rows := strings.Split(cv.Plain(), "\n")

		glory := columnOf(t, rows[5], "Glory Box", 0)
		assert.Equal(t, dim, cv.StyleAt(glory, 5).FG, "a row behind the dialog dims")

		artist := columnOf(t, rows[9], "Massive Attack", 40)
		assert.NotEqual(t, dim, cv.StyleAt(artist, 9).FG, "the dialog keeps its colors")
	})

	synctest.Test(t, func(t *testing.T) {
		board := "settings-appearance-120x36-new-theme"
		cv := buildOf(t, board)(t, board, 120, 36).Screen().Frame()
		rows := strings.Split(cv.Plain(), "\n")

		artists := columnOf(t, rows[2], "Artists", 0)
		assert.NotEqual(t, dim, cv.StyleAt(artists, 2).FG, "the theme editor does not dim")
	})
}
