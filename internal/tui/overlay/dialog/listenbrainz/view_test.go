// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// TestDialogDraw covers the dialog drawn as its board shows it. It shows the title and the line
// that names the page with the token. Then come the masked field with its caret and Cancel and
// Link.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	d.Paste(settings.BoardToken)

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[8], "╭─ Link ListenBrainz ─")
	assert.Contains(t, rows[10], "Copy your user token from listenbrainz.org/settings")
	assert.Contains(t, rows[13], strings.Repeat(style.GlyphMask, len(settings.BoardToken))+style.GlyphCaret)
	assert.Contains(t, rows[18], "Cancel    Link")
	assert.NotContains(t, cv.Plain(), settings.BoardToken, "the token never shows")
	assert.Equal(t, signin.LinkFormGaps(1), d.Gaps())
}
