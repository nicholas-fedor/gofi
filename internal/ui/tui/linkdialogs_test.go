// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// TestDrawLinkIntro covers the line that names the page to visit: its text in the body text on
// the surface, and the page in the accent, bold and underlined, as the Link Plex dialog draws
// its page.
func TestDrawLinkIntro(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(64, 4, pal.Base)
	drawLinkIntro(cv, &layout.Rect{Col: 0, Row: 0, Width: 64, Height: 4}, plexOpenCopy, lastfmAuthPageCopy,
		lastfmAllowCopy, pal)

	link := pal.Style(theme.Accent, theme.Surface, true)
	link.Underline = true

	row := cv.Render()
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Surface, false)), designtest.StyleAt(t, row, "Open"))
	assert.Equal(t, designtest.StyleCode(t, link), designtest.StyleAt(t, row, lastfmAuthPageCopy))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Surface, false)), designtest.StyleAt(t, row, " and allow"))
}

// TestLinkFormLayout covers a link dialog's form sitting two rows below where a form starts,
// below its intro line, as the link boards draw it: two rows taller, its blank rows below the
// intro line two rows lower, the one below the top border where it was, and the row below the
// intro line among them.
func TestLinkFormLayout(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 13, linkFormHeight(1), "the Link ListenBrainz board")
	assert.Equal(t, 16, linkFormHeight(2), "the Link Last.fm board")
	assert.Equal(t, []int{9, 1, 8, 11, 3}, linkFormGaps(1), "the rows the board leaves blank")
	assert.Equal(t, scrobbleChangedMsg{}, scrobbleChanged()())
}
