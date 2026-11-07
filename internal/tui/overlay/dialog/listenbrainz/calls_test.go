// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/listenbrainz/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// deps returns the dialog's dependencies over linker, with its calls run at once.
func deps(t *testing.T, linker Linker) Deps {
	t.Helper()

	return Deps{Linker: linker, Run: designtest.Run(t)}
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

	d := New(deps(t, linker))
	for _, r := range settings.BoardToken {
		d.Key(string(r), string(r))
	}

	before, after := d.token.Shown()
	assert.Equal(t, strings.Repeat(style.GlyphMask, len(settings.BoardToken)), before+after, "the token shows masked")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.token.Empty(), "the token left its field")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.Status())
	assert.Nil(t, d.link(), "one link at a time")

	next, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, signindialog.LinkedMsg{}, next())
}

// TestLinkFails covers an empty token, which the dialog refuses. It also covers a token
// ListenBrainz refuses, which says why and leaves the dialog open with the field empty.
func TestLinkFails(t *testing.T) {
	t.Parallel()

	flow := signin.Once(nil)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.ListenBrainz, scrobble.MethodToken, mock.Anything).
		Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, scrobble.ListenBrainz, flow).Return("", listenbrainz.ErrBadToken).Once()

	d := New(deps(t, linker))

	cmd, _ := d.Click(LinkControl)
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the user token", Tone: form.ToneFailed}, d.Status())

	d.focus.At = TokenControl
	d.Paste("wrong-token")
	assert.Equal(t, form.ToneNone, d.Status().Tone, "a paste clears the status")

	cmd, _ = d.press()
	require.NotNil(t, cmd)

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: badTokenCopy, Tone: form.ToneFailed}, d.Status())
	assert.False(t, d.linking)
}
