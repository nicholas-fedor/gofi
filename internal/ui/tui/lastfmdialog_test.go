// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// lastfmAccount is the API account the Link Last.fm tests type, distinctive so they can look
// for it.
var lastfmAccount = lastfmtest.Account{
	Key: "tui-fm-key-SECRET-5555", Secret: "tui-fm-secret-SECRET-6666", User: boardUser,
	Session: "tui-fm-session-SECRET-7777",
}

// startedLink starts a real sign-in against a fake Last.fm, for the dialog to hold.
func startedLink(t *testing.T) *scrobble.LastfmLink {
	t.Helper()

	fake := lastfmtest.New(t, lastfmAccount)

	link, err := scrobble.StartLastfm(t.Context(), fake.URL(), secrets.New(lastfmAccount.Key),
		secrets.New(lastfmAccount.Secret), http.DefaultClient)
	require.NoError(t, err)

	return link
}

// typeAccount types the API account into the dialog's fields.
func typeAccount(dialog *lastfmDialog) {
	dialog.paste(lastfmAccount.Key)
	dialog.key(keymap.NextFocus, "")
	dialog.paste(lastfmAccount.Secret)
}

// TestLastfmDialogLinks covers linking Last.fm: the API account, typed masked, leaves its fields
// as the sign-in starts, the page where the user allows gofi shows while the wait runs, Copy
// link puts the page on the clipboard, and the linked account shows with Done, which closes the
// dialog.
func TestLastfmDialogLinks(t *testing.T) {
	t.Parallel()

	link := startedLink(t)
	linker := mocks.NewMockScrobbleLinker(t)
	linker.EXPECT().StartLastfm(mock.Anything, mock.MatchedBy(func(key secrets.Secret) bool {
		return key.Reveal() == lastfmAccount.Key
	}), mock.MatchedBy(func(secret secrets.Secret) bool {
		return secret.Reveal() == lastfmAccount.Secret
	})).Return(link, nil).Once()
	linker.EXPECT().WaitLastfm(mock.Anything, link).Return(boardUser, nil).Once()

	dialog := newLastfmDialog(t.Context(), linker, testRun(t))
	typeAccount(dialog)

	cmd, closed := dialog.key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, dialog.apiKey.empty())
	assert.True(t, dialog.secret.empty(), "the API account left its fields")
	assert.Nil(t, dialog.start(), "one start at a time")

	wait, _, ok := dialog.land(cmd())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, lastfmWaiting, dialog.phase)
	assert.Equal(t, flowStatus{text: plexWaitingCopy, tone: toneBusy}, dialog.status)
	assert.Nil(t, dialog.field(), "no field takes keys while the sign-in waits")

	copied, _ := dialog.press()
	require.NotNil(t, copied)
	assert.Contains(t, copied(), lastfmAccount.Key, "the clipboard gets the page with the API key")

	told, closed, ok := dialog.land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, scrobbleChangedMsg{}, told())
	assert.Equal(t, lastfmDone, dialog.phase)
	assert.Equal(t, flowStatus{text: "Linked as nick", tone: toneDone}, dialog.status)
	assert.True(t, link.Page().Empty(), "the sign-in is dropped once it is stored")

	_, closed = dialog.key(keymap.Enter, "")
	assert.True(t, closed, "Done closes the dialog")
}

// TestLastfmDialogControls covers Cancel and esc closing the dialog in each step, a paste and
// an edit clearing the status, the focus moving from the API key to the shared secret on enter,
// a call the dialog no longer waits for being dropped, and the fields, the wait and the sign-in
// dropped as the dialog closes.
func TestLastfmDialogControls(t *testing.T) {
	t.Parallel()

	dialog := newLastfmDialog(t.Context(), nil, testRun(t))
	dialog.status = flowStatus{text: "x", tone: toneFailed}

	dialog.key("a", "a")
	assert.Equal(t, toneNone, dialog.status.tone)

	dialog.key(keymap.Enter, "")
	assert.Equal(t, lastfmSecretControl, dialog.focus.at, "enter moves on from the API key")

	_, closed := dialog.click(lastfmCancelControl)
	assert.True(t, closed)

	_, closed = dialog.key(keymap.Esc, "")
	assert.True(t, closed)

	link := startedLink(t)
	dialog.started(&lastfmStartedMsg{err: nil, link: link, owner: dialog, gen: 0})

	dialog.paste("ignored")
	_, closed = dialog.key("down", "")
	assert.False(t, closed)
	assert.Equal(t, lastfmWaitCancelControl, dialog.focus.at)

	_, closed = dialog.key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the waiting dialog")

	dialog.gen = 4
	_, _, ok := dialog.land(lastfmLinkedMsg{err: nil, owner: dialog, user: "", gen: 3})
	assert.True(t, ok, "an old call is the dialog's, and is dropped")

	_, _, ok = dialog.land(scrobbleChangedMsg{})
	assert.False(t, ok)

	dialog.release()
	assert.Nil(t, dialog.cancel)
	assert.True(t, link.Page().Empty())

	dialog.phase = lastfmPhase(9)
	_, closed = dialog.press()
	assert.False(t, closed)
}
