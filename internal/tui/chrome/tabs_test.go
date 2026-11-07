// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawTabs covers the tab strip: each tab as its number and title with no cells between
// them, the open tab in the selection colors, and a zone per tab that opens its view.
func TestDrawTabs(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(40, 1, pal.Base)
	tabs := []Tab{{Title: "Artists", Number: 1}, {Title: "Albums", Number: 2}}

	drawTabs(cv, 0, tabs, 2, pal)

	assert.Equal(t, "   1 Artists  2 Albums                  ", cv.Plain())
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(16, 0))
	assert.Equal(t, pal.Style(theme.Text, theme.Surface, false), cv.StyleAt(5, 0))

	albums := zoneOf(t, cv, TabZone{Number: 2})
	assert.Equal(t, [2]int{13, 10}, [2]int{albums.Col, albums.Width})
}
