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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
		dialog.key(string(r), string(r))
	}

	before, after := dialog.token.shown()
	assert.Equal(t, strings.Repeat(glyphMask, len(boardToken)), before+after, "the token shows masked")

	cmd, closed := dialog.key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, dialog.token.empty(), "the token left its field")
	assert.Equal(t, flowStatus{text: connectingCopy, tone: toneBusy}, dialog.status)
	assert.Nil(t, dialog.link(), "one link at a time")

	next, closed, ok := dialog.land(cmd())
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

	cmd, _ := dialog.click(listenBrainzLinkControl)
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the user token", tone: toneFailed}, dialog.status)

	dialog.focus.at = listenBrainzTokenControl
	dialog.paste("wrong-token")
	assert.Equal(t, toneNone, dialog.status.tone, "a paste clears the status")

	cmd, _ = dialog.press()
	require.NotNil(t, cmd)

	_, closed, ok := dialog.land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, flowStatus{text: badTokenCopy, tone: toneFailed}, dialog.status)
	assert.False(t, dialog.linking)
}

// TestListenBrainzDialogControls covers the focus keys, Cancel and esc closing the dialog, an
// edit clearing the status, clicks, a link the dialog no longer waits for being dropped, and
// the token wiped as the dialog closes.
func TestListenBrainzDialogControls(t *testing.T) {
	t.Parallel()

	dialog := newListenBrainzDialog(nil, testRun(t))
	dialog.status = flowStatus{text: "x", tone: toneFailed}

	dialog.key("a", "a")
	assert.Equal(t, toneNone, dialog.status.tone)

	_, closed := dialog.click(listenBrainzTokenControl)
	assert.False(t, closed, "a click on the field focuses it")

	dialog.key(keymap.NextFocus, "")
	dialog.paste("ignored")
	assert.Len(t, dialog.token.runes, 1, "the paste reaches no button")

	_, closed = dialog.key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = dialog.key(keymap.Esc, "")
	assert.True(t, closed)

	_, closed = dialog.key("down", "")
	assert.False(t, closed)

	_, closed = dialog.click(listenBrainzControls)
	assert.False(t, closed)

	dialog.gen = 3
	_, closed, ok := dialog.land(listenBrainzLinkedMsg{err: nil, owner: dialog, gen: 2})
	assert.True(t, ok)
	assert.False(t, closed, "an old link is dropped")

	_, _, ok = dialog.land(scrobbleChangedMsg{})
	assert.False(t, ok)

	dialog.release()
	assert.True(t, dialog.token.empty())
}

// TestListenBrainzDialogDraw covers the dialog drawn as its board shows it: the title, the line
// that names the page with the token, the masked field with its caret, and Cancel and Link.
func TestListenBrainzDialogDraw(t *testing.T) {
	t.Parallel()

	dialog := newListenBrainzDialog(nil, testRun(t))
	dialog.paste(boardToken)

	pal := gofiPalette(t)
	cv := canvas.New(120, 30, pal.Base)
	dialog.draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[8], "╭─ Link ListenBrainz ─")
	assert.Contains(t, rows[10], "Copy your user token from listenbrainz.org/settings")
	assert.Contains(t, rows[13], strings.Repeat(glyphMask, len(boardToken))+style.GlyphCaret)
	assert.Contains(t, rows[18], "Cancel    Link")
	assert.NotContains(t, cv.Plain(), boardToken, "the token never shows")
	assert.Equal(t, linkFormGaps(1), dialog.gaps())
}
