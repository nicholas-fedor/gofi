// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// drawnLastfm draws the Link Last.fm dialog over the area above the 120x36 player and returns
// its plain rows.
func drawnLastfm(t *testing.T, d *Dialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(designtest.DialogArea().Width, designtest.DialogArea().Height, pal.Base)
	area := designtest.DialogArea()
	d.Draw(cv, &area, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestDialogDraw covers each step drawn as its board shows it:
//   - the form with its two masked fields.
//   - the step that waits, with the page and Copy link.
//   - the account linked, with Done.
//
// Each step has its own blank rows for a short area to leave out.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	typeAccount(d)

	rows := drawnLastfm(t, d)
	assert.Contains(t, rows[7], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[9], "Create an API account at last.fm/api/account/create")
	assert.Contains(t, rows[12], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Key)))
	assert.Contains(t, rows[15], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Secret))+style.GlyphCaret)
	assert.Contains(t, rows[20], "Cancel    Continue")
	assert.Equal(t, signin.LinkFormGaps(formFields), d.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, settings.LastfmAccount().Key)
	}

	d.started(&startedMsg{err: nil, flow: &heldFlow{closed: atomic.Bool{}}, page: settings.BoardPage, owner: d, gen: 0})

	rows = drawnLastfm(t, d)
	assert.Contains(t, rows[10], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[12], "Open last.fm/api/auth and allow gofi to scrobble.")
	assert.Contains(t, rows[14], "◐ Waiting for approval")
	assert.Contains(t, rows[16], "Copy link")
	assert.Contains(t, rows[16], "Cancel")
	assert.Equal(t, []int{5, 1, 3, 7}, d.Gaps())

	d.linked(&linkedMsg{err: nil, owner: d, user: settings.BoardUser, gen: 0})

	rows = drawnLastfm(t, d)
	assert.Contains(t, rows[11], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[13], "✓ Linked as nick")
	assert.Contains(t, rows[15], "Done")
	assert.Equal(t, []int{3, 1, 5}, d.Gaps())

	d.phase = phase(9)
	assert.Contains(t, drawnLastfm(t, d)[9], "Create an API account", "an unknown step draws the form")
	assert.Equal(t, signin.LinkFormGaps(formFields), d.Gaps())
}
