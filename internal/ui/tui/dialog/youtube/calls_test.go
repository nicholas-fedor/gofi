// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// ytLanded hands the dialog the message a command delivers, and fails the test when the dialog
// does not take it.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - cmd: the command.
//
// Returns:
//   - tea.Cmd: the command the outcome starts.
//   - bool: whether the dialog closed.
func ytLanded(t *testing.T, d *Dialog[testSource], cmd tea.Cmd) (tea.Cmd, bool) {
	t.Helper()
	require.NotNil(t, cmd)

	next, closed, ok := d.Land(cmd())
	require.True(t, ok)

	return next, closed
}

// TestYouTubeGoogleFails covers the failures of a Google account's add, each back on the form with
// its fields kept and the focus on Add source: a client Google refuses at the start, and a
// sign-in the user denied, an API the project has not enabled and a code that ran out during the
// wait, whose countdown stops it.
func TestYouTubeGoogleFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		start error
		wait  error
		name  string
		want  string
	}{
		{name: "client", start: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient), want: badClientCopy},
		{name: "denied", wait: google.ErrDenied, want: deniedCopy},
		{name: "api", wait: fmt.Errorf("read the channel: %w", google.ErrAPIDisabled), want: apiDisabledCopy},
		{name: "quota", wait: google.ErrQuota, want: quotaCopy},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr, adder.Err = tt.start, tt.wait

			d := New(deps(t, adder), youtube.ModeGoogle)
			d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

			wait, _ := ytLanded(t, d, d.add())
			if tt.wait != nil {
				batch, ok := wait().(tea.BatchMsg)
				require.True(t, ok)

				_, closed := ytLanded(t, d, batch[0])
				require.False(t, closed)
			}

			assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status)
			assert.Equal(t, phaseChoosing, d.phase)
			assert.False(t, d.showsCode())
			assert.Equal(t, addControl, d.focus)
			assert.Equal(t, designtest.BoardClientSecret, d.clientSecret.Text(), "the fields stay for another try")
		})
	}
}

// TestYouTubeCountdown covers the code's countdown: each tick moves it on while the code is
// valid, and once it runs out the wait stops and the form says so, where a later tick does
// nothing.
func TestYouTubeCountdown(t *testing.T) {
	t.Parallel()

	now := designtest.Now()
	adder := newFakeYouTube(t)
	adder.Hold = true

	clocked := deps(t, adder)
	clocked.Now = func() time.Time { return now }

	d := New(clocked, youtube.ModeGoogle)
	d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

	_, _ = ytLanded(t, d, d.add())
	require.Equal(t, phaseWaiting, d.phase)

	tick := tickMsg{owner: d, gen: d.gen}

	next, _, ok := d.Land(tick)
	require.True(t, ok)
	assert.NotNil(t, next, "the countdown moves on")

	now = d.expires

	next, _, ok = d.Land(tick)
	require.True(t, ok)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.status)
	assert.Equal(t, phaseChoosing, d.phase)
	assert.Nil(t, d.cancel, "the wait stopped")

	next, _, ok = d.Land(tick)
	require.True(t, ok)
	assert.Nil(t, next, "a tick after the wait does nothing")
}

// TestYouTubeGoogleNoKeyring covers a Google account's add while no secrets store answers, or
// the secrets file is locked: the dialog hands over to the flow that opens the store, which opens
// the dialog again on the Google account, for a new source and for one signed in to again. An
// edit that turns the Google account on opens its Edit dialog again with the row checked, and
// one that turns it off opens its Edit dialog again as the source is.
func TestYouTubeGoogleNoKeyring(t *testing.T) {
	t.Parallel()

	for _, cause := range []error{secrets.ErrUnavailable, secrets.ErrLocked, secrets.ErrNoFile} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr = fmt.Errorf("open secrets: %w", cause)

			d := New(deps(t, adder), youtube.ModeGoogle)
			d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

			handover, closed := ytLanded(t, d, d.add())
			require.False(t, closed)
			require.NotNil(t, handover)

			msg, ok := handover().(SecretsMsg)
			require.True(t, ok)
			require.ErrorIs(t, msg.Err, cause)
			assert.Equal(t, ReopenAdd, msg.Reopen)
			require.NotNil(t, msg.Form, "the ask carries the form")
			assert.Equal(t, designtest.BoardClientID, msg.Form.clientID.Reveal())

			src := boardSource()
			again := NewSignIn(deps(t, adder), src)

			handover, _ = ytLanded(t, again, again.Open())
			require.NotNil(t, handover)

			msg, ok = handover().(SecretsMsg)
			require.True(t, ok)
			assert.Equal(t, SecretsMsg{Err: msg.Err, Form: nil, Key: boardYouTubeKey, Reopen: ReopenSignIn}, msg)

			on := youtubeEdit(t, adder, boardCookiesLogin())
			on.check(googleControl)
			on.clientID, on.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

			handover, _ = ytLanded(t, on, on.add())
			require.NotNil(t, handover)

			msg, ok = handover().(SecretsMsg)
			require.True(t, ok)
			assert.Equal(t, SecretsMsg{Err: msg.Err, Form: nil, Key: boardYouTubeKey, Reopen: ReopenEditGoogle}, msg)

			adder.Err = adder.StartErr
			off := youtubeEdit(t, adder, youtube.Login{Cookies: nil, Channel: "nick", Google: true})
			off.toggle(googleControl)

			handover, _ = ytLanded(t, off, off.add())
			require.NotNil(t, handover)

			msg, ok = handover().(SecretsMsg)
			require.True(t, ok)
			assert.Equal(t, SecretsMsg{Err: msg.Err, Form: nil, Key: boardYouTubeKey, Reopen: ReopenEdit}, msg)
		})
	}
}

// TestYouTubeSignInAgain covers signing in to a source's Google account again: the dialog asks
// Google for a code with the client the source keeps as it opens, shows it, and the approved
// sign-in closes the dialog as a relink. A failed sign-in shows why in place of the code.
func TestYouTubeSignInAgain(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	src := boardSource()
	d := NewSignIn(deps(t, adder), src)

	wait, closed := ytLanded(t, d, d.Open())
	require.False(t, closed)
	require.NotNil(t, d.link)

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok)

	msg, ok := batch[0]().(AddedMsg[testSource])
	require.True(t, ok)
	assert.True(t, msg.Relinked)

	_, closed, ok = d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.Called())

	failing := newFakeYouTube(t)
	failing.StartErr = google.ErrInvalidClient
	refused := NewSignIn(deps(t, failing), src)

	_, closed = ytLanded(t, refused, refused.Open())
	assert.False(t, closed)
	assert.Equal(t, phaseFailed, refused.phase)
	assert.True(t, refused.showsCode())
	assert.Nil(t, refused.link)
	assert.Equal(t, form.Status{Text: badClientCopy, Tone: form.ToneFailed}, refused.status)
}

// TestYouTubeStaleOutcomes covers outcomes the dialog no longer waits for: another dialog's check
// of yt-dlp, an add of an earlier call, and the end of a wait the dialog stopped itself.
func TestYouTubeStaleOutcomes(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)
	other := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)

	_, _, ok := d.Land(probedMsg{owner: other, tools: designtest.BoardToolchain()})
	assert.False(t, ok)
	assert.Equal(t, checkingYtdlpCopy, d.probe.Text)

	add := d.add()
	require.NotNil(t, add)

	stale := AddedMsg[testSource]{Err: nil, Owner: d, Gen: d.gen - 1, Relinked: false}

	_, closed, ok := d.Land(stale)
	assert.True(t, ok, "the dialog's own outcome")
	assert.False(t, closed, "of a call it no longer waits for")

	canceled := AddedMsg[testSource]{Err: context.Canceled, Owner: d, Gen: d.gen, Relinked: false}

	next, closed, ok := d.Land(canceled)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status, "a wait it stopped says nothing")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
