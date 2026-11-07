// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawLinkIntro covers the line that names the page to visit. Its text is in the body text
// on the surface. The page is in the accent, bold and underlined, as the Link Plex dialog draws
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

// TestLinkFormLayout covers a link dialog's form as the link boards draw it. It sits below its
// intro line, two rows below where a form starts:
//   - the form is two rows taller.
//   - its blank rows below the intro line are two rows lower.
//   - the one below the top border is where it was.
//   - the row below the intro line is among them.
func TestLinkFormLayout(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 13, LinkFormHeight(1), "the Link ListenBrainz board")
	assert.Equal(t, 16, LinkFormHeight(2), "the Link Last.fm board")
	assert.Equal(t, []int{9, 1, 8, 11, 3}, LinkFormGaps(1), "the rows the board leaves blank")
}

// TestDrawLinkForm covers a link dialog's form drawn two rows below where a form starts, its
// field's label on the row below the intro line's blank row.
func TestDrawLinkForm(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	box := layout.Rect{Col: 0, Row: 0, Width: LinkWidth, Height: LinkFormHeight(1)}
	cv := canvas.New(box.Width, box.Height, pal.Base)
	field := form.NewInput("")

	DrawLinkForm(cv, &box, []form.Field{{Tag: nil, Input: &field, Label: "User token", Focused: true}},
		&form.Status{Text: "", Tone: form.ToneNone}, nil, pal)

	assert.Contains(t, strings.Split(cv.Plain(), "\n")[form.Top+linkIntroRows], "User token")
}
