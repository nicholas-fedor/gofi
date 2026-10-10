// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// drawnPlex draws the Link Plex dialog over the rows above the player at 120x36 and returns
// the frame as text.
func drawnPlex(t *testing.T, d *plexDialog) (*canvas.Canvas, string) {
	t.Helper()

	pal := gofiPalette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.width, area.height, pal.base)

	d.draw(cv, &area, pal)

	return cv, cv.Plain()
}

// TestPlexDrawChoices covers the servers to choose from, the chosen one marked, with Cancel and
// Add source, the server in focus underlined.
func TestPlexDrawChoices(t *testing.T) {
	t.Parallel()

	d := plexBoard(t)
	d.phase, d.choices, d.choice = plexChoosing, []plex.Resource{{Name: "Den"}, {Name: "Attic"}}, 1
	d.focus = focusRing{at: 1, count: 4}

	cv, frame := drawnPlex(t, d)

	for _, want := range []string{"╭─ Link Plex ─", chooseServerCopy, "○ Den", "● Attic", "Cancel    Add source"} {
		assert.Contains(t, frame, want)
	}

	assert.NotContains(t, frame, "K 7 Q 4")

	col, row := 37, 13
	style := gofiPalette(t).style(theme.Text, theme.Surface, true)
	style.Underline = true
	assert.Equal(t, style, cv.StyleAt(col, row), "the server in focus is underlined")
}

// TestPlexDrawStates covers the dialog before plex.tv gives a code, connecting with no code, a
// code whose expiry plex.tv did not say, and a sign-in that failed, which drops the code.
func TestPlexDrawStates(t *testing.T) {
	t.Parallel()

	starting := newPlexDialog(t.Context(), newFakePlex(t), testRun(t), designNow, "")
	_, frame := drawnPlex(t, starting)
	assert.Contains(t, frame, "Open plex.tv/link and enter:")
	assert.Contains(t, frame, "◐ "+connectingCopy)

	d := plexBoard(t)
	d.expires = time.Time{}
	assert.Equal(t, flowStatus{text: plexWaitingCopy, tone: toneBusy}, d.waitingStatus())

	d.fail(errFake)

	_, frame = drawnPlex(t, d)
	assert.NotContains(t, frame, "K 7 Q 4")
	assert.Contains(t, frame, "× Fake failure")

	d.phase = plexChoosing
	_, _ = d.click(-1)
	require.Equal(t, plexChoosing, d.phase)
}
