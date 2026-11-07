// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/signin"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm/mocks"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// errFake is a failure the tests hand the linker.
var errFake = errors.New("fake failure")

// TestStartFails covers the form refusing an empty field. It also covers a refused API account
// going back to the form to say so, with the focus on the API key.
func TestStartFails(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount, mock.Anything).
		Return(nil, &lastfm.APIError{Message: "Invalid API key", Code: 10}).Once()

	d := New(deps(t, linker))

	d.Click(continueControl)
	assert.Equal(t, form.Status{Text: "Enter the API key", Tone: form.ToneFailed}, d.Status())

	d.focus.At = keyControl
	d.Paste("k-wrong")
	d.Click(continueControl)
	assert.Equal(t, form.Status{Text: "Enter the shared secret", Tone: form.ToneFailed}, d.Status())

	d.focus.At = secretControl
	d.Paste("s-wrong")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	again, _, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.Nil(t, again)
	assert.Equal(t, formPhase, d.phase)
	assert.Equal(t, form.Status{Text: wrongAPIAccountCopy, Tone: form.ToneFailed}, d.Status())
	assert.Equal(t, keyControl, d.focus.At)
}

// TestWaitEnds covers the wait ending without a link:
//   - the user does not allow gofi in time.
//   - another failure says what failed.
//   - a wait the dialog stopped itself changes nothing.
func TestWaitEnds(t *testing.T) {
	t.Parallel()

	// tests lists the wait's failures and the status line each leaves.
	tests := []struct {
		name string
		err  error
		want form.Status
	}{
		{"not allowed", lastfm.ErrNotAllowed, form.Status{Text: notAllowedCopy, Tone: form.ToneFailed}},
		{"timed out", context.DeadlineExceeded, form.Status{Text: notAllowedCopy, Tone: form.ToneFailed}},
		{"failed", errFake, form.Status{Text: "Fake failure", Tone: form.ToneFailed}},
		{"stopped", context.Canceled, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := New(deps(t, nil))
			d.started(&startedMsg{err: nil, flow: &heldFlow{closed: atomic.Bool{}}, page: settings.BoardPage, owner: d, gen: 0})

			assert.Nil(t, d.linked(&linkedMsg{err: tt.err, owner: d, user: "", gen: 0}))
			assert.Equal(t, tt.want, d.Status())
			assert.Nil(t, d.cancel, "the wait stopped")
		})
	}
}

// TestStartShowsNoPage covers a sign-in whose first step shows no page, which fails the start
// and closes the flow.
func TestStartShowsNoPage(t *testing.T) {
	t.Parallel()

	account := settings.LastfmAccount()
	flow := signin.Once(func(context.Context) (signin.Result, error) { return signin.Result{}, nil })
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount, mock.Anything).
		Return(flow, nil).Once()

	d := New(deps(t, linker))
	typeAccount(d)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	msg, ok := cmd().(startedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errNoPage)
	assert.Nil(t, msg.flow)
	assert.NotEmpty(t, account.Key)
}

// TestStopsTheWait covers closing the dialog stopping the wait it runs.
func TestStopsTheWait(t *testing.T) {
	t.Parallel()

	waiting := settings.NewLastfm()
	waiting.Hold = true

	d := New(deps(t, waiting))
	wait := d.started(&startedMsg{
		err: nil, flow: &heldFlow{closed: atomic.Bool{}}, page: settings.BoardPage, owner: d, gen: 0,
	})

	done := make(chan tea.Msg, 1)

	go func() { done <- wait() }()

	d.Release()

	msg, ok := (<-done).(linkedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, context.Canceled)
	assert.Contains(t, msg.err.Error(), "canceled")
}
