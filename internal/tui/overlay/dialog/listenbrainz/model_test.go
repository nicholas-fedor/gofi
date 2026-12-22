// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// deps returns the dialog's dependencies over linker, with its calls run at once.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//
// Returns:
//   - listenBrainzDeps: the dependencies.
func deps(t *testing.T, linker link.Linker) listenBrainzDeps {
	t.Helper()

	return listenBrainzDeps{Linker: linker, Run: designtest.Run(t)}
}

// drawn returns the rows of the dialog as it draws over the board's dialog area.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - []string: the rows.
func drawn(t *testing.T, d *listenBrainzDialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return strings.Split(designtest.CaretPlain(cv), "\n")
}

// TestNew covers the dialog as it opens, with an empty, masked token in focus and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))

	assert.Equal(t, 0, designtest.Control(t, d, userTokenCopy))
	assert.Equal(t, designtest.Control(t, d, userTokenCopy), designtest.Focused(t, d))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, designtest.StatusLine(t, d))
	assert.NotContains(t, strings.Join(drawn(t, d), "\n"), caption.TestCopy, "the dialog tests nothing")
}

// TestLink covers linking ListenBrainz. The token, typed masked, leaves its field for the linker,
// which checks and stores it. The linked service closes the dialog and tells the Settings view.
func TestLink(t *testing.T) {
	t.Parallel()

	flow := signin.Once(nil)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.ListenBrainz, scrobble.MethodToken,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Secrets[scrobble.FieldToken].Reveal() == settings.BoardToken
		})).Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, scrobble.ListenBrainz, flow).Return(settings.BoardUser, nil).Once()

	d := newDialog(deps(t, linker))
	for _, r := range settings.BoardToken {
		d.Key(string(r), string(r))
	}

	assert.Contains(t, drawn(t, d)[13], strings.Repeat(style.GlyphMask, len(settings.BoardToken)),
		"the token shows masked")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.NotContains(t, drawn(t, d)[13], style.GlyphMask, "the token left its field")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	again, _ := d.Click(designtest.Control(t, d, linkCopy))
	assert.Nil(t, again, "one link at a time")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d),
		"a second press leaves the link's status line")

	again, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, again)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	next, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, ask.LinkedMsg{}, next())
}

// TestLinkFails covers an empty token, which the dialog refuses, and a token ListenBrainz refuses.
// The dialog says why and is still open with the field empty.
func TestLinkFails(t *testing.T) {
	t.Parallel()

	flow := signin.Once(nil)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.ListenBrainz, scrobble.MethodToken, mock.Anything).
		Return(flow, nil).Twice()
	linker.EXPECT().Link(mock.Anything, scrobble.ListenBrainz, flow).Return("", listenbrainz.ErrBadToken).Twice()

	d := newDialog(deps(t, linker))

	cmd, _ := d.Click(designtest.Control(t, d, linkCopy))
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the user token", Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, userTokenCopy))
	d.Paste("wrong-token")
	assert.Equal(t, form.ToneNone, designtest.StatusLine(t, d).Tone, "a paste clears the status")

	cmd, _ = d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: badTokenCopy, Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Paste("wrong-again")

	cmd, _ = d.Key(keymap.Enter, "")
	assert.NotNil(t, cmd, "the failed link is no longer in flight")

	d.Land(cmd())
}

// TestDialogKey covers the dialog's keys:
//   - the focus keys move the focus.
//   - Cancel and esc close the dialog.
//   - an edit clears the status.
//   - a paste goes into the token only while the token has focus.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))
	d.Click(designtest.Control(t, d, linkCopy))
	require.Equal(t, form.ToneFailed, designtest.StatusLine(t, d).Tone)

	d.Click(designtest.Control(t, d, userTokenCopy))
	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, designtest.StatusLine(t, d).Tone)

	d.Key(keymap.NextFocus, "")
	d.Paste("ignored")
	d.Key("b", "b")
	assert.Contains(t, drawn(t, d)[13], style.GlyphMask+" ", "the paste and the keys reach no button")
	assert.NotContains(t, drawn(t, d)[13], style.GlyphMask+style.GlyphMask)

	_, closed := d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	_, closed = d.Key("down", "")
	assert.False(t, closed)
}

// TestDialogLand covers three cases:
//   - a link the dialog no longer waits for is dropped.
//   - a message that is no outcome of its own is left alone.
//   - the token is wiped as the dialog closes.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	flow := signin.Once(nil)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.ListenBrainz, scrobble.MethodToken, mock.Anything).
		Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, scrobble.ListenBrainz, flow).Return("", listenbrainz.ErrBadToken).Once()

	d := newDialog(deps(t, linker))
	d.Paste("token")

	first, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, first)

	old := first()
	d.Land(old)
	d.Paste("token")

	second, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, second, "the second link waits")

	_, closed, ok := d.Land(old)
	assert.True(t, ok)
	assert.False(t, closed, "an old link is dropped")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Paste("token")
	d.Release()
	assert.NotContains(t, drawn(t, d)[13], style.GlyphMask, "the token is wiped")
}

// TestDialogDraw covers the dialog drawn as its board shows it. It shows the title and the line
// with the page that shows the token. Then come the masked field with its caret and Cancel and
// Link.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))
	d.Paste(settings.BoardToken)

	rows := drawn(t, d)
	assert.Contains(t, rows[8], "╭─ Link ListenBrainz ─")
	assert.Contains(t, rows[10], "Copy your user token from listenbrainz.org/settings")
	assert.Contains(t, rows[13], strings.Repeat(style.GlyphMask, len(settings.BoardToken))+designtest.CaretMark)
	assert.Contains(t, rows[18], "Cancel    Link")
	assert.NotContains(t, strings.Join(rows, "\n"), settings.BoardToken, "the token never shows")
	assert.Equal(t, signindialog.LinkFormGaps(1), d.Gaps())
}

// TestDialogClick covers three clicks:
//   - a click on the field focuses it.
//   - a click past the controls does nothing.
//   - a click on Cancel closes the dialog.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))
	d.Key(keymap.NextFocus, "")
	d.Key(keymap.NextFocus, "")
	require.Equal(t, designtest.Control(t, d, linkCopy), designtest.Focused(t, d))

	_, closed := d.Click(designtest.Control(t, d, userTokenCopy))
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, designtest.Control(t, d, userTokenCopy), designtest.Focused(t, d))

	_, closed = d.Click(designtest.Control(t, d, linkCopy) + 1)
	assert.False(t, closed)

	_, closed = d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)
}
