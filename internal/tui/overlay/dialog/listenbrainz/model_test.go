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
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// deps returns the dialog's dependencies over linker, with its calls run at once.
func deps(t *testing.T, linker link.Linker) Deps {
	t.Helper()

	return Deps{Linker: linker, Run: designtest.Run(t)}
}

// drawn returns the rows of the dialog as it draws over the board's dialog area.
func drawn(t *testing.T, d *Dialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return strings.Split(cv.Plain(), "\n")
}

// TestNew covers the dialog as it opens: an empty, masked token in focus and no status line.
func TestNew(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))

	assert.Equal(t, 0, d.Control(scrobble.FieldToken))
	assert.Equal(t, d.Control(scrobble.FieldToken), d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())
	assert.Equal(t, -1, d.Control(account.TestControl), "the dialog tests nothing")
}

// TestLink covers linking ListenBrainz. The token, typed masked, leaves its field for the link.
// The linker checks and stores it. The linked service closes the dialog and tells the Settings
// view.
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
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.Status())

	again, _ := d.Click(d.Control(account.ActionControl))
	assert.Nil(t, again, "one link at a time")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.Status(),
		"a second press leaves the link's status line")

	again, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, again)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.Status())

	next, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, ask.LinkedMsg{}, next())
}

// TestLinkFails covers an empty token, which the dialog refuses. It also covers a token
// ListenBrainz refuses, which says why and leaves the dialog open with the field empty.
func TestLinkFails(t *testing.T) {
	t.Parallel()

	flow := signin.Once(nil)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.ListenBrainz, scrobble.MethodToken, mock.Anything).
		Return(flow, nil).Twice()
	linker.EXPECT().Link(mock.Anything, scrobble.ListenBrainz, flow).Return("", listenbrainz.ErrBadToken).Twice()

	d := newDialog(deps(t, linker))

	cmd, _ := d.Click(d.Control(account.ActionControl))
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the user token", Tone: form.ToneFailed}, d.Status())

	d.Click(d.Control(scrobble.FieldToken))
	d.Paste("wrong-token")
	assert.Equal(t, form.ToneNone, d.Status().Tone, "a paste clears the status")

	cmd, _ = d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: badTokenCopy, Tone: form.ToneFailed}, d.Status())

	d.Paste("wrong-again")

	cmd, _ = d.Key(keymap.Enter, "")
	assert.NotNil(t, cmd, "the failed link is no longer in flight")

	d.Land(cmd())
}

// TestDialogKey covers the dialog's keys:
//   - the focus keys move the focus.
//   - Cancel and esc close the dialog.
//   - an edit clears the status.
//   - a paste reaches the token only while it has focus.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))
	d.Click(d.Control(account.ActionControl))
	require.Equal(t, form.ToneFailed, d.Status().Tone)

	d.Click(d.Control(scrobble.FieldToken))
	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, d.Status().Tone)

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
// that names the page with the token. Then come the masked field with its caret and Cancel and
// Link.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	d := newDialog(deps(t, nil))
	d.Paste(settings.BoardToken)

	rows := drawn(t, d)
	assert.Contains(t, rows[8], "╭─ Link ListenBrainz ─")
	assert.Contains(t, rows[10], "Copy your user token from listenbrainz.org/settings")
	assert.Contains(t, rows[13], strings.Repeat(style.GlyphMask, len(settings.BoardToken))+style.GlyphCaret)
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
	require.Equal(t, d.Control(account.ActionControl), d.Focus())

	_, closed := d.Click(d.Control(scrobble.FieldToken))
	assert.False(t, closed, "a click on the field focuses it")
	assert.Equal(t, d.Control(scrobble.FieldToken), d.Focus())

	_, closed = d.Click(d.Control(account.ActionControl) + 1)
	assert.False(t, closed)

	_, closed = d.Click(d.Control(account.CancelControl))
	assert.True(t, closed)
}
