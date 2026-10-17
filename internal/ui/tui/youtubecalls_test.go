// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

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
func ytLanded(t *testing.T, d *youtubeDialog, cmd tea.Cmd) (tea.Cmd, bool) {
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
			adder.startErr, adder.err = tt.start, tt.wait

			d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeGoogle)
			d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

			wait, _ := ytLanded(t, d, d.add())
			if tt.wait != nil {
				batch, ok := wait().(tea.BatchMsg)
				require.True(t, ok)

				_, closed := ytLanded(t, d, batch[0])
				require.False(t, closed)
			}

			assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status)
			assert.Equal(t, youtubeChoosing, d.phase)
			assert.False(t, d.showsCode())
			assert.Equal(t, youtubeAddControl, d.focus)
			assert.Equal(t, boardClientSecret, d.clientSecret.Text(), "the fields stay for another try")
		})
	}
}

// TestYouTubeCountdown covers the code's countdown: each tick moves it on while the code is
// valid, and once it runs out the wait stops and the form says so, where a later tick does
// nothing.
func TestYouTubeCountdown(t *testing.T) {
	t.Parallel()

	now := designNow()
	adder := newFakeYouTube(t)
	adder.hold = true

	d := newYouTubeDialog(t.Context(), adder, testRun(t), func() time.Time { return now }, youtube.ModeGoogle)
	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

	_, _ = ytLanded(t, d, d.add())
	require.Equal(t, youtubeWaiting, d.phase)

	tick := youtubeTickMsg{owner: d, gen: d.gen}

	next, _, ok := d.Land(tick)
	require.True(t, ok)
	assert.NotNil(t, next, "the countdown moves on")

	now = d.expires

	next, _, ok = d.Land(tick)
	require.True(t, ok)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: codeExpiredCopy, Tone: form.ToneFailed}, d.status)
	assert.Equal(t, youtubeChoosing, d.phase)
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

	for _, cause := range []error{secrets.ErrUnavailable, errSecretsLocked, secrets.ErrNoFile} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.startErr = fmt.Errorf("open secrets: %w", cause)

			d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeGoogle)
			d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

			handover, closed := ytLanded(t, d, d.add())
			require.False(t, closed)
			require.NotNil(t, handover)

			msg, ok := handover().(secretsCheckedMsg)
			require.True(t, ok)
			require.ErrorIs(t, msg.err, cause)
			assert.Equal(t, flowYouTubeGoogle, msg.flow.kind)
			require.NotNil(t, msg.flow.form, "the flow carries the form")
			assert.Equal(t, boardClientID, msg.flow.form.clientID.Reveal())
			assert.Equal(t, keyringFileControl, msg.choice)

			src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
			again := newYouTubeSignIn(t.Context(), adder, testRun(t), designNow, &src)

			handover, _ = ytLanded(t, again, again.open())
			require.NotNil(t, handover)

			msg, ok = handover().(secretsCheckedMsg)
			require.True(t, ok)
			assert.Equal(t, serverFlow{key: boardYouTubeKey, kind: flowSignIn}, msg.flow)

			on := youtubeEdit(t, adder, boardCookiesLogin())
			on.check(youtubeGoogleControl)
			on.clientID, on.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

			handover, _ = ytLanded(t, on, on.add())
			require.NotNil(t, handover)

			msg, ok = handover().(secretsCheckedMsg)
			require.True(t, ok)
			assert.Equal(t, serverFlow{key: boardYouTubeKey, kind: flowEditYouTubeGoogle}, msg.flow)

			adder.err = adder.startErr
			off := youtubeEdit(t, adder, youtube.Login{Cookies: nil, Channel: "nick", Google: true})
			off.toggle(youtubeGoogleControl)

			handover, _ = ytLanded(t, off, off.add())
			require.NotNil(t, handover)

			msg, ok = handover().(secretsCheckedMsg)
			require.True(t, ok)
			assert.Equal(t, serverFlow{key: boardYouTubeKey, kind: flowEdit}, msg.flow)
		})
	}
}

// TestYouTubeSignInAgain covers signing in to a source's Google account again: the dialog asks
// Google for a code with the client the source keeps as it opens, shows it, and the approved
// sign-in closes the dialog as a relink. A failed sign-in shows why in place of the code.
func TestYouTubeSignInAgain(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
	d := newYouTubeSignIn(t.Context(), adder, testRun(t), designNow, &src)

	wait, closed := ytLanded(t, d, d.open())
	require.False(t, closed)
	require.NotNil(t, d.link)

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok)

	msg, ok := batch[0]().(youtubeAddedMsg)
	require.True(t, ok)
	assert.True(t, msg.relinked)

	_, closed, ok = d.Land(msg)
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.called())

	failing := newFakeYouTube(t)
	failing.startErr = google.ErrInvalidClient
	refused := newYouTubeSignIn(t.Context(), failing, testRun(t), designNow, &src)

	_, closed = ytLanded(t, refused, refused.open())
	assert.False(t, closed)
	assert.Equal(t, youtubeFailed, refused.phase)
	assert.True(t, refused.showsCode())
	assert.Nil(t, refused.link)
	assert.Equal(t, form.Status{Text: badClientCopy, Tone: form.ToneFailed}, refused.status)
}

// TestYouTubeStaleOutcomes covers outcomes the dialog no longer waits for: another dialog's check
// of yt-dlp, an add of an earlier call, and the end of a wait the dialog stopped itself.
func TestYouTubeStaleOutcomes(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)
	other := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	_, _, ok := d.Land(youtubeProbedMsg{owner: other, tools: boardToolchain()})
	assert.False(t, ok)
	assert.Equal(t, checkingYtdlpCopy, d.probe.Text)

	add := d.add()
	require.NotNil(t, add)

	stale := youtubeAddedMsg{err: nil, owner: d, src: Source{}, gen: d.gen - 1, relinked: false}

	_, closed, ok := d.Land(stale)
	assert.True(t, ok, "the dialog's own outcome")
	assert.False(t, closed, "of a call it no longer waits for")

	canceled := youtubeAddedMsg{err: context.Canceled, owner: d, src: Source{}, gen: d.gen, relinked: false}

	next, closed, ok := d.Land(canceled)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: addingCopy, Tone: form.ToneBusy}, d.status, "a wait it stopped says nothing")

	_, _, ok = d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)
}
