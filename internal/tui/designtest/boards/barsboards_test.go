// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestRowsLoadingBars covers the colors of the rows that load on their board. The bars are on
// surface-alt. The band of the border color crosses them where the board's clock puts it, at
// columns 6 to 13.
func TestRowsLoadingBars(t *testing.T) {
	t.Parallel()

	th := designtest.Palette(t).Theme

	synctest.Test(t, func(t *testing.T) {
		cv := rowsLoadingBoard(t, "albums-80x24-rows-loading", 80, 24).Screen().Frame()

		assert.Equal(t, th.Color(theme.SurfaceAlt), cv.StyleAt(3, 11).BG, "a bar")
		assert.Equal(t, th.Color(theme.Border), cv.StyleAt(6, 11).BG, "the band")
		assert.Equal(t, th.Color(theme.Border), cv.StyleAt(13, 17).BG, "the band runs down every row")
		assert.Equal(t, th.Color(theme.SurfaceAlt), cv.StyleAt(14, 11).BG, "past the band")
	})
}
