// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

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
	DrawLinkIntro(cv, &layout.Rect{Col: 0, Row: 0, Width: 64, Height: 4}, OpenCopy, "last.fm/api/auth",
		" and allow gofi to scrobble.", pal)

	link := pal.Style(theme.Accent, theme.Surface, true)
	link.Underline = true

	row := cv.Render()
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Surface, false)), designtest.StyleAt(t, row, "Open"))
	assert.Equal(t, designtest.StyleCode(t, link), designtest.StyleAt(t, row, "last.fm/api/auth"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Surface, false)), designtest.StyleAt(t, row, " and allow"))
}
