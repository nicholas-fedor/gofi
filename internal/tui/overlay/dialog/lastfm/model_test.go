// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errFake is a failure the tests give the linker.
var errFake = errors.New("fake failure")

// deps returns the dialog's dependencies over linker, with its calls run at once under the test's
// context.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//
// Returns:
//   - lastfmDeps: the dependencies.
func deps(t *testing.T, linker link.Linker) lastfmDeps {
	t.Helper()

	return lastfmDeps{Parent: t.Context(), Linker: linker, Run: designtest.Run(t)}
}

// typeAccount types the API account into the dialog's fields.
//
// Parameters:
//   - d: the dialog.
func typeAccount(d *account.Dialog) {
	account := settings.LastfmAccount()

	d.Paste(account.Key)
	d.Key(keymap.NextFocus, "")
	d.Paste(account.Secret)
}

// drawnLastfm draws the Link Last.fm dialog over the area above the 120x36 player and returns
// its plain rows.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - []string: the rows.
func drawnLastfm(t *testing.T, d *account.Dialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(designtest.DialogArea().Width, designtest.DialogArea().Height, pal.Base)
	area := designtest.DialogArea()
	d.Draw(cv, &area, pal)

	return strings.Split(designtest.CaretPlain(cv), "\n")
}

// waiting returns the dialog over linker with its sign-in started, waiting for the user to allow
// gofi, and the wait's command, which the test runs when it chooses.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//
// Returns:
//   - *account.Dialog: the dialog.
//   - tea.Cmd: the wait's command.
func waiting(t *testing.T, linker link.Linker) (*account.Dialog, tea.Cmd) {
	t.Helper()

	d := newDialog(deps(t, linker))
	t.Cleanup(d.Release)

	typeAccount(d)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)

	return d, wait
}

// TestNew covers the dialog as it opens. The form shows both fields masked and empty, with the
// focus on the API key and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))

	assert.Equal(t, designtest.Control(t, d, apiKeyCopy), designtest.Focused(t, d))
	assert.Equal(t, 1, designtest.Control(t, d, sharedSecretCopy))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, designtest.StatusLine(t, d))

	typeAccount(d)

	rows := drawnLastfm(t, d)
	assert.Contains(t, rows[12], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Key)))
	assert.Contains(t, rows[15], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Secret)))
}

// TestDialogLand covers a call the dialog no longer waits for being dropped, and a message that
// is no outcome of its own being left alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	linker := settings.NewLastfm()
	linker.StartErr = errFake

	d := newDialog(deps(t, linker))
	typeAccount(d)

	first, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, first)

	old := first()
	d.Land(old)

	typeAccount(d)

	second, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, second)

	_, _, ok := d.Land(old)
	assert.True(t, ok, "an old call is the dialog's, and is dropped")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}

// TestDialogDraw covers each step drawn as its board shows it:
//   - the form with its two masked fields.
//   - the step that waits, with the page and Copy link.
//   - the account linked, with Done.
//
// Each step has its own blank rows for a short area to leave out.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d, wait := waiting(t, settings.NewLastfm())

	rows := drawnLastfm(t, d)
	assert.Contains(t, rows[10], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[12], "Open last.fm/api/auth and allow gofi to scrobble.")
	assert.Contains(t, rows[14], "◐ Waiting for approval")
	assert.Contains(t, rows[16], "Copy link")
	assert.Contains(t, rows[16], "Cancel")
	assert.Equal(t, []int{5, 1, 3, 7}, d.Gaps())

	d.Land(wait())

	rows = drawnLastfm(t, d)
	assert.Contains(t, rows[11], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[13], "✓ Linked as nick")
	assert.Contains(t, rows[15], "Done")
	assert.Equal(t, []int{3, 1, 5}, d.Gaps())

	form := newDialog(deps(t, nil))
	typeAccount(form)

	rows = drawnLastfm(t, form)
	assert.Contains(t, rows[7], "╭─ Link Last.fm ─")
	assert.Contains(t, rows[9], "Create an API account at last.fm/api/account/create")
	assert.Contains(t, rows[12], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Key)))
	assert.Contains(t, rows[15], strings.Repeat(style.GlyphMask, len(settings.LastfmAccount().Secret))+designtest.CaretMark)
	assert.Contains(t, rows[20], "Cancel    Continue")
	assert.Equal(t, signindialog.LinkFormGaps(2), form.Gaps())

	for _, row := range rows {
		assert.NotContains(t, row, settings.LastfmAccount().Key)
	}
}

// TestDialogClick covers three clicks:
//   - a click on a field focuses it.
//   - a click on a button presses it.
//   - a click out of the focus order does nothing.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))

	_, closed := d.Click(designtest.Control(t, d, sharedSecretCopy))
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, d, sharedSecretCopy), designtest.Focused(t, d))

	_, closed = d.Click(designtest.Control(t, d, box.ContinueCopy) + 1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)
}
