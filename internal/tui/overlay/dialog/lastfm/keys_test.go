// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/signin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// deps returns the dialog's dependencies over linker, with its calls run at once under the
// test's context.
func deps(t *testing.T, linker Linker) Deps {
	t.Helper()

	return Deps{Parent: t.Context(), Linker: linker, Run: designtest.Run(t)}
}

// heldFlow is a sign-in that shows the boards' page and records whether it was closed.
type heldFlow struct {
	// closed reports whether the flow was closed.
	closed atomic.Bool
}

// Close records the close.
//
// Returns:
//   - error: always nil.
func (f *heldFlow) Close() error {
	f.closed.Store(true)

	return nil
}

// Next shows the boards' page.
//
// Returns:
//   - signin.Step: the page.
//   - error: always nil.
//

func (*heldFlow) Next(context.Context) (signin.Step, error) {
	return signin.Prompt{Listening: nil, Paste: nil, Code: "", URL: settings.BoardPage, Redirect: "", Expires: 0}, nil
}

// typeAccount types the API account into the dialog's fields.
func typeAccount(d *Dialog) {
	account := settings.LastfmAccount()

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

	account := settings.LastfmAccount()
	flow := &heldFlow{closed: atomic.Bool{}}
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Secrets[scrobble.FieldAPIKey].Reveal() == account.Key &&
				in.Secrets[scrobble.FieldSharedSecret].Reveal() == account.Secret
		})).Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, scrobble.Lastfm, flow).Return(settings.BoardUser, nil).Once()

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
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.Status())
	assert.Nil(t, d.field(), "no field takes keys while the sign-in waits")

	copied, _ := d.press()
	require.NotNil(t, copied)
	assert.Contains(t, copied(), settings.BoardPage, "the clipboard gets the page")

	told, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, ask.LinkedMsg{}, told())
	assert.Equal(t, donePhase, d.phase)
	assert.Equal(t, form.Status{Text: "Linked as nick", Tone: form.ToneDone}, d.Status())
	assert.True(t, flow.closed.Load(), "the sign-in is dropped once it is stored")
	assert.Empty(t, d.page)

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

	flow := &heldFlow{closed: atomic.Bool{}}
	d.started(&startedMsg{err: nil, flow: flow, page: settings.BoardPage, owner: d, gen: 0})

	d.Paste("ignored")
	_, closed = d.Key("down", "")
	assert.False(t, closed)
	assert.Equal(t, waitCancelControl, d.focus.At)

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the waiting dialog")

	d.Release()
	assert.Nil(t, d.cancel)
	assert.True(t, flow.closed.Load())

	d.phase = phase(9)
	_, closed = d.press()
	assert.False(t, closed)
}
