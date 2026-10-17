// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// board returns Link Plex as its board shows it: the code waiting for approval with 14:32 left,
// and the focus on Copy link.
func board(t *testing.T) *Dialog {
	t.Helper()

	linker := designtest.NewPlex(t)
	linker.Hold = true

	d := newDialog(t, linker, designtest.Now, "")

	_, _, ok := d.Land(d.Open()())
	require.True(t, ok)
	require.Equal(t, phaseWaiting, d.phase)

	d.expires = designtest.Now().Add(designtest.BoardPlexLeft)

	t.Cleanup(d.Release)

	return d
}

// drawnPlex draws the Link Plex dialog over the rows above the player at 120x36 and returns
// the frame as text.
func drawnPlex(t *testing.T, d *Dialog) (*canvas.Canvas, string) {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv, cv.Plain()
}

// TestPlexDrawChoices covers the servers to choose from, the chosen one marked, with Cancel and
// Add source, the server in focus underlined.
func TestPlexDrawChoices(t *testing.T) {
	t.Parallel()

	d := board(t)
	d.phase, d.choices, d.choice = phaseChoosing, []plex.Resource{{Name: "Den"}, {Name: "Attic"}}, 1
	d.focus = form.Focus{At: 1, Count: 4}

	cv, frame := drawnPlex(t, d)

	for _, want := range []string{"╭─ Link Plex ─", chooseServerCopy, "○ Den", "● Attic", "Cancel    Add source"} {
		assert.Contains(t, frame, want)
	}

	assert.NotContains(t, frame, "K 7 Q 4")

	col, row := 37, 13
	paint := designtest.Palette(t).Style(theme.Text, theme.Surface, true)
	paint.Underline = true
	assert.Equal(t, paint, cv.StyleAt(col, row), "the server in focus is underlined")
}

// TestPlexDrawStates covers the dialog before plex.tv gives a code, connecting with no code, a
// code whose expiry plex.tv did not say, and a sign-in that failed, which drops the code.
func TestPlexDrawStates(t *testing.T) {
	t.Parallel()

	starting := newDialog(t, designtest.NewPlex(t), designtest.Now, "")
	_, frame := drawnPlex(t, starting)
	assert.Contains(t, frame, "Open plex.tv/link and enter:")
	assert.Contains(t, frame, "◐ "+status.ConnectingCopy)

	d := board(t)
	d.expires = time.Time{}
	assert.Equal(t, form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}, d.waitingStatus())

	d.fail(errFake)

	_, frame = drawnPlex(t, d)
	assert.NotContains(t, frame, "K 7 Q 4")
	assert.Contains(t, frame, "× Fake failure")

	d.phase = phaseChoosing
	_, _ = d.Click(-1)
	require.Equal(t, phaseChoosing, d.phase)
}
