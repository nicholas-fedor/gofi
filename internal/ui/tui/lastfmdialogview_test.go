// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// drawnLastfm draws the Link Last.fm dialog over the area above the 120x36 player and returns
// its plain rows.
func drawnLastfm(t *testing.T, dialog *lastfmDialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	dialog.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestLastfmDialogDraw covers each step drawn as its board shows it: the form with its two
// masked fields, the step that waits with the page and Copy link, and the account linked with
// Done, each with its own blank rows for a short area to leave out.
func TestLastfmDialogDraw(t *testing.T) {
	t.Parallel()

	dialog := newLastfmDialog(t.Context(), nil, testRun(t))
	typeAccount(dialog)

	rows := drawnLastfm(t, dialog)
	assert.Contains(t, rows[7], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[9], "Create an API account at last.fm/api/account/create")
	assert.Contains(t, rows[12], strings.Repeat(style.GlyphMask, len(lastfmAccount.Key)))
	assert.Contains(t, rows[15], strings.Repeat(style.GlyphMask, len(lastfmAccount.Secret))+style.GlyphCaret)
	assert.Contains(t, rows[20], "Cancel    Continue")
	assert.Equal(t, linkFormGaps(lastfmFormFields), dialog.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, lastfmAccount.Key)
	}

	dialog.started(&lastfmStartedMsg{err: nil, link: startedLink(t), owner: dialog, gen: 0})

	rows = drawnLastfm(t, dialog)
	assert.Contains(t, rows[10], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[12], "Open last.fm/api/auth and allow gofi to scrobble.")
	assert.Contains(t, rows[14], "◐ Waiting for approval")
	assert.Contains(t, rows[16], "Copy link")
	assert.Contains(t, rows[16], "Cancel")
	assert.Equal(t, []int{5, 1, 3, 7}, dialog.Gaps())

	dialog.linked(&lastfmLinkedMsg{err: nil, owner: dialog, user: boardUser, gen: 0})

	rows = drawnLastfm(t, dialog)
	assert.Contains(t, rows[11], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[13], "✓ Linked as nick")
	assert.Contains(t, rows[15], "Done")
	assert.Equal(t, []int{3, 1, 5}, dialog.Gaps())

	dialog.phase = lastfmPhase(9)
	assert.Contains(t, drawnLastfm(t, dialog)[9], "Create an API account", "an unknown step draws the form")
	assert.Equal(t, linkFormGaps(lastfmFormFields), dialog.Gaps())
}

// TestLastfmDialogClick covers a click on a field focusing it, a click on a button pressing it,
// and a click out of the focus order doing nothing.
func TestLastfmDialogClick(t *testing.T) {
	t.Parallel()

	dialog := newLastfmDialog(t.Context(), nil, testRun(t))

	_, closed := dialog.Click(lastfmSecretControl)
	assert.False(t, closed)
	assert.Equal(t, lastfmSecretControl, dialog.focus.At)

	_, closed = dialog.Click(lastfmFormControls)
	assert.False(t, closed)

	_, closed = dialog.Click(lastfmCancelControl)
	assert.True(t, closed)
}
