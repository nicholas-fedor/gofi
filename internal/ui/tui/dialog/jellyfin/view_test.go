// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// board returns Add Jellyfin as its Quick Connect board shows it: the server's address, and the
// code waiting for approval, with the focus on Use password.
func board(t *testing.T) *Dialog {
	t.Helper()

	adder := designtest.NewJellyfin(t)
	adder.Hold = true

	d := newTestDialog(t, adder, nil)
	d.url = form.NewInput(designtest.BoardJellyfinURL)
	d.focus.At = usePasswordControl

	_, _, ok := d.Land(d.start()())
	require.True(t, ok)
	require.NotNil(t, d.flow)

	return d
}

// drawnJellyfin draws the Add Jellyfin dialog over the rows above the player at 120x36 and
// returns the frame as text.
func drawnJellyfin(t *testing.T, d *Dialog) string {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	return cv.Plain()
}

// TestJellyfinDrawModes covers the Quick Connect mode before the server gave a code, which shows
// no code, and the password mode, which shows the form of Add Navidrome / Subsonic with Quick
// Connect in place of Test.
func TestJellyfinDrawModes(t *testing.T) {
	t.Parallel()

	d := newTestDialog(t, designtest.NewJellyfin(t), nil)

	frame := drawnJellyfin(t, d)
	assert.Contains(t, frame, "╭─ Add Jellyfin ─")
	assert.NotContains(t, frame, quickConnectCodeCopy)
	assert.Contains(t, frame, "Use password")

	d.focus.At = usePasswordControl
	d.Key(keymap.Enter, "")

	frame = drawnJellyfin(t, d)
	for _, want := range []string{signindialog.ServerURLCopy, signindialog.UsernameCopy, signindialog.PasswordCopy, quickConnectCopy, "Cancel    Add source"} {
		assert.Contains(t, frame, want)
	}

	signIn := newTestDialog(t, designtest.NewJellyfin(t), &signindialog.Source{Key: boardJellyfinKey, Name: "Den", URL: designtest.BoardJellyfinURL, User: "nick"})
	signIn.focus.At = usePasswordControl
	signIn.Key(keymap.Enter, "")
	assert.Contains(t, drawnJellyfin(t, signIn), "Cancel    Sign in")
}

// TestJellyfinPlainWarning covers the same warning in both modes of the Add Jellyfin dialog.
func TestJellyfinPlainWarning(t *testing.T) {
	t.Parallel()

	d := board(t)
	d.url = form.NewInput("http://jellyfin.example.com:8096")

	text, _ := designtest.WarningRow(t, d, dialogWidth, formFields)
	assert.Equal(t, form.PlainWarningCopy, text, "Quick Connect")

	d.withPassword, d.focus.At = true, userControl

	text, _ = designtest.WarningRow(t, d, dialogWidth, formFields)
	assert.Equal(t, form.PlainWarningCopy, text, "password")

	d.focus.At = urlControl

	text, _ = designtest.WarningRow(t, d, dialogWidth, formFields)
	assert.NotContains(t, text, form.PlainWarningCopy, "the field has focus")

	d.url, d.focus.At = form.NewInput("http://10.0.0.5:8096"), userControl

	text, _ = designtest.WarningRow(t, d, dialogWidth, formFields)
	assert.Empty(t, text, "a private address")
}
