// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// drawnJellyfin draws the Add Jellyfin dialog over the rows above the player at 120x36 and
// returns the frame as text.
func drawnJellyfin(t *testing.T, d *jellyfinDialog) string {
	t.Helper()

	pal := designtest.Palette(t)
	area := dialogArea(120, 36)
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv.Plain()
}

// TestJellyfinDrawModes covers the Quick Connect mode before the server gave a code, which shows
// no code, and the password mode, which shows the form of Add Navidrome / Subsonic with Quick
// Connect in place of Test.
func TestJellyfinDrawModes(t *testing.T) {
	t.Parallel()

	d := newTestJellyfinDialog(t, newFakeJellyfin(t), nil)

	frame := drawnJellyfin(t, d)
	assert.Contains(t, frame, "╭─ Add Jellyfin ─")
	assert.NotContains(t, frame, quickConnectCodeCopy)
	assert.Contains(t, frame, "Use password")

	d.focus.At = jellyfinUsePasswordControl
	d.Key(keymap.Enter, "")

	frame = drawnJellyfin(t, d)
	for _, want := range []string{serverURLCopy, usernameCopy, passwordCopy, quickConnectCopy, "Cancel    Add source"} {
		assert.Contains(t, frame, want)
	}

	signIn := newTestJellyfinDialog(t, newFakeJellyfin(t), &Source{Key: boardJellyfinKey, Name: "Den"})
	signIn.focus.At = jellyfinUsePasswordControl
	signIn.Key(keymap.Enter, "")
	assert.Contains(t, drawnJellyfin(t, signIn), "Cancel    Sign in")
}

// TestJellyfinPlainWarning covers the same warning in both modes of the Add Jellyfin dialog.
func TestJellyfinPlainWarning(t *testing.T) {
	t.Parallel()

	d := jellyfinBoard(t)
	d.url = form.NewInput("http://jellyfin.example.com:8096")

	text, _ := warningRow(t, d, jellyfinWidth)
	assert.Equal(t, form.PlainWarningCopy, text, "Quick Connect")

	d.withPassword, d.focus.At = true, jellyfinUserControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.Equal(t, form.PlainWarningCopy, text, "password")

	d.focus.At = jellyfinURLControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.NotContains(t, text, form.PlainWarningCopy, "the field has focus")

	d.url, d.focus.At = form.NewInput("http://10.0.0.5:8096"), jellyfinUserControl

	text, _ = warningRow(t, d, jellyfinWidth)
	assert.Empty(t, text, "a private address")
}
