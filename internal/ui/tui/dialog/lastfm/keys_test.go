// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// deps returns the dialog's dependencies over linker, with its calls run at once under the
// test's context.
func deps(t *testing.T, linker Linker) Deps {
	t.Helper()

	return Deps{Parent: t.Context(), Linker: linker, Run: designtest.Run(t)}
}

// startedLink starts a real sign-in against a fake Last.fm, for the dialog to hold.
func startedLink(t *testing.T) *scrobble.LastfmLink {
	t.Helper()

	account := designtest.LastfmAccount()
	fake := lastfmtest.New(t, account)

	link, err := scrobble.StartLastfm(t.Context(), fake.URL(), secrets.New(account.Key), secrets.New(account.Secret),
		http.DefaultClient)
	require.NoError(t, err)

	return link
}

// typeAccount types the API account into the dialog's fields.
func typeAccount(d *Dialog) {
	account := designtest.LastfmAccount()

	d.Paste(account.Key)
	d.Key(keymap.NextFocus, "")
	d.Paste(account.Secret)
}

// TestLinks covers linking Last.fm:
//   - the API account, typed masked, leaves its fields as the sign-in starts.
//   - the page where the user allows gofi shows while the wait runs.
//   - Copy link puts the page on the clipboard.
//   - the linked account shows with Done, which closes the dialog.
func TestLinks(t *testing.T) {
	t.Parallel()

	account := designtest.LastfmAccount()
	link := startedLink(t)
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().StartLastfm(mock.Anything, mock.MatchedBy(func(key secrets.Secret) bool {
		return key.Reveal() == account.Key
	}), mock.MatchedBy(func(secret secrets.Secret) bool {
		return secret.Reveal() == account.Secret
	})).Return(link, nil).Once()
	linker.EXPECT().WaitLastfm(mock.Anything, link).Return(designtest.BoardUser, nil).Once()

	d := New(deps(t, linker))
	typeAccount(d)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.True(t, d.apiKey.Empty())
	assert.True(t, d.secret.Empty(), "the API account left its fields")
	assert.Nil(t, d.start(), "one start at a time")

	wait, _, ok := d.Land(cmd())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, waitingPhase, d.phase)
	assert.Equal(t, form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}, d.Status())
	assert.Nil(t, d.field(), "no field takes keys while the sign-in waits")

	copied, _ := d.press()
	require.NotNil(t, copied)
	assert.Contains(t, copied(), account.Key, "the clipboard gets the page with the API key")

	told, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, signin.LinkedMsg{}, told())
	assert.Equal(t, donePhase, d.phase)
	assert.Equal(t, form.Status{Text: "Linked as nick", Tone: form.ToneDone}, d.Status())
	assert.True(t, link.Page().Empty(), "the sign-in is dropped once it is stored")

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Done closes the dialog")
}

// TestDialogKey covers the dialog's keys:
//   - Cancel and esc close the dialog in each step.
//   - a paste and an edit clear the status.
//   - enter moves the focus from the API key to the shared secret.
//   - the fields, the wait and the sign-in are dropped as the dialog closes.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := New(deps(t, nil))
	d.status = form.Status{Text: "x", Tone: form.ToneFailed}

	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, d.Status().Tone)

	d.Key(keymap.Enter, "")
	assert.Equal(t, secretControl, d.focus.At, "enter moves on from the API key")

	_, closed := d.Click(cancelControl)
	assert.True(t, closed)

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	link := startedLink(t)
	d.started(&startedMsg{err: nil, link: link, owner: d, gen: 0})

	d.Paste("ignored")
	_, closed = d.Key("down", "")
	assert.False(t, closed)
	assert.Equal(t, waitCancelControl, d.focus.At)

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the waiting dialog")

	d.Release()
	assert.Nil(t, d.cancel)
	assert.True(t, link.Page().Empty())

	d.phase = phase(9)
	_, closed = d.press()
	assert.False(t, closed)
}
