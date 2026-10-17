// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestListenBrainzDialogLinks covers linking ListenBrainz: the token, typed masked, leaves its
// field for the link, which the linker checks and stores, and the linked service closes the
// dialog and tells the Settings view.
func TestListenBrainzDialogLinks(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockScrobbleLinker(t)
	linker.EXPECT().LinkListenBrainz(mock.Anything, mock.MatchedBy(func(token secrets.Secret) bool {
		return token.Reveal() == boardToken
	})).Return(boardUser, nil).Once()

	dialog := newListenBrainzDialog(linker, testRun(t))
	for _, r := range boardToken {
		dialog.Key(string(r), string(r))
	}

	before, after := dialog.token.Shown()
	assert.Equal(t, strings.Repeat(style.GlyphMask, len(boardToken)), before+after, "the token shows masked")

	cmd, closed := dialog.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, dialog.token.Empty(), "the token left its field")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, dialog.status)
	assert.Nil(t, dialog.link(), "one link at a time")

	next, closed, ok := dialog.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, scrobbleChangedMsg{}, next())
}

// TestListenBrainzDialogFails covers an empty token, which the dialog refuses, and a token
// ListenBrainz refuses, which says why and leaves the dialog open with the field empty.
func TestListenBrainzDialogFails(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockScrobbleLinker(t)
	linker.EXPECT().LinkListenBrainz(mock.Anything, mock.Anything).Return("", listenbrainz.ErrBadToken).Once()

	dialog := newListenBrainzDialog(linker, testRun(t))

	cmd, _ := dialog.Click(listenBrainzLinkControl)
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the user token", Tone: form.ToneFailed}, dialog.status)

	dialog.focus.At = listenBrainzTokenControl
	dialog.Paste("wrong-token")
	assert.Equal(t, form.ToneNone, dialog.status.Tone, "a paste clears the status")

	cmd, _ = dialog.press()
	require.NotNil(t, cmd)

	_, closed, ok := dialog.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: badTokenCopy, Tone: form.ToneFailed}, dialog.status)
	assert.False(t, dialog.linking)
}

// TestListenBrainzDialogControls covers the focus keys, Cancel and esc closing the dialog, an
// edit clearing the status, clicks, a link the dialog no longer waits for being dropped, and
// the token wiped as the dialog closes.
func TestListenBrainzDialogControls(t *testing.T) {
	t.Parallel()

	dialog := newListenBrainzDialog(nil, testRun(t))
	dialog.status = form.Status{Text: "x", Tone: form.ToneFailed}

	dialog.Key("a", "a")
	assert.Equal(t, form.ToneNone, dialog.status.Tone)

	_, closed := dialog.Click(listenBrainzTokenControl)
	assert.False(t, closed, "a click on the field focuses it")

	dialog.Key(keymap.NextFocus, "")
	dialog.Paste("ignored")
	assert.Equal(t, "a", dialog.token.Text(), "the paste reaches no button")

	_, closed = dialog.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = dialog.Key(keymap.Esc, "")
	assert.True(t, closed)

	_, closed = dialog.Key("down", "")
	assert.False(t, closed)

	_, closed = dialog.Click(listenBrainzControls)
	assert.False(t, closed)

	dialog.gen = 3
	_, closed, ok := dialog.Land(listenBrainzLinkedMsg{err: nil, owner: dialog, gen: 2})
	assert.True(t, ok)
	assert.False(t, closed, "an old link is dropped")

	_, _, ok = dialog.Land(scrobbleChangedMsg{})
	assert.False(t, ok)

	dialog.Release()
	assert.True(t, dialog.token.Empty())
}

// TestListenBrainzDialogDraw covers the dialog drawn as its board shows it: the title, the line
// that names the page with the token, the masked field with its caret, and Cancel and Link.
func TestListenBrainzDialogDraw(t *testing.T) {
	t.Parallel()

	dialog := newListenBrainzDialog(nil, testRun(t))
	dialog.Paste(boardToken)

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	dialog.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[8], "╭─ Link ListenBrainz ─")
	assert.Contains(t, rows[10], "Copy your user token from listenbrainz.org/settings")
	assert.Contains(t, rows[13], strings.Repeat(style.GlyphMask, len(boardToken))+style.GlyphCaret)
	assert.Contains(t, rows[18], "Cancel    Link")
	assert.NotContains(t, cv.Plain(), boardToken, "the token never shows")
	assert.Equal(t, linkFormGaps(1), dialog.Gaps())
}
