// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/oauth"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSoundCloudPasteWins covers the race of the wait and the paste: with the wait for the
// browser running, a pasted address approves the sign-in and reads Adding…, the wait then ends
// at once without trading the code again, the source is added once, and the dialog closes.
func TestSoundCloudPasteWins(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	d, wait := startedDialog(t, adder)

	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status)
	assert.Equal(t, addressControl, d.focus.At, "the focus is in the address field")

	waited := make(chan any, 1)

	go func() { waited <- wait() }()

	d.Paste(adder.Fake.Approve(t, d.prompt.URL))

	paste, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, paste)

	follow, closed, ok := d.Land(paste())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, follow, "the running wait adds the source")
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok = d.Land(<-waited)
	require.True(t, ok)
	assert.True(t, closed, "the add closes the dialog")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called(), "the source is added once")
}

// TestSoundCloudPasteAfterWait covers a paste that approves the sign-in after the wait stopped:
// the dialog starts the wait again, which ends at once and adds the source.
func TestSoundCloudPasteAfterWait(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	d, _ := startedDialog(t, adder)

	d.waiting = false
	d.Paste(adder.Fake.Approve(t, d.prompt.URL))

	paste, _ := d.Key(keymap.Enter, "")

	add, _, _ := d.Land(paste())
	require.NotNil(t, add, "the paste starts the add")

	_, closed, _ := d.Land(add())
	assert.True(t, closed)
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
}

// TestSoundCloudBrowserApproves covers the browser reaching gofi's listener: the wait trades the
// code and the source is added, with nothing pasted.
func TestSoundCloudBrowserApproves(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	d, wait := startedDialog(t, adder)

	_, closed, ok := d.Land(designtest.ApprovedWait(t, adder.Fake, d.prompt.URL, wait))
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
}

// TestSoundCloudNoListener covers a redirect address another program holds: the wait says gofi
// cannot listen there, and the pasted address still signs in.
func TestSoundCloudNoListener(t *testing.T) {
	t.Parallel()

	var config net.ListenConfig

	taken, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	adder := newFake(t)
	adder.Listen = taken.Addr().String()

	d, wait := startedDialog(t, adder)
	require.Error(t, d.prompt.Listening)
	assert.Equal(t, form.Status{
		Text: "Cannot listen on " + adder.Listen + " · paste the address", Tone: form.ToneWarn,
	}, d.status)

	waited := make(chan any, 1)

	go func() { waited <- wait() }()

	d.Paste(adder.Fake.Approve(t, d.prompt.URL))

	paste, _ := d.Key(keymap.Enter, "")
	d.Land(paste())

	_, closed, _ := d.Land(<-waited)
	assert.True(t, closed, "the paste signs in without the listener")
}

// TestSoundCloudCancelCloses covers every way the dialog closes stopping the listener: Cancel
// and esc release the dialog, whose link stops listening, and a start that lands after its
// dialog closed stops listening at once.
func TestSoundCloudCancelCloses(t *testing.T) {
	t.Parallel()

	for _, key := range []string{keymap.Esc, keymap.Enter} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			d, _ := startedDialog(t, newFake(t))
			redirect := d.prompt.Redirect
			require.True(t, designtest.Listening(t, redirect))

			d.focus.At = waitCancelControl

			_, closed := d.Key(key, "")
			require.True(t, closed)

			d.Release()
			assert.False(t, designtest.Listening(t, redirect), "the listener stops as the dialog closes")
			assert.Nil(t, d.flow)
		})
	}

	d := formDialog(t, newFake(t))
	start, _ := d.Key(keymap.Enter, "")

	d.Release()

	msg, ok := start().(startedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, context.Canceled)
	assert.Nil(t, msg.flow, "a start for a closed dialog keeps no sign-in")
}

// TestSoundCloudPasteRefused covers the pastes the wait refuses in place: an empty field, an
// address that is not the redirect address, and one of another sign-in, each saying why while
// the wait goes on.
func TestSoundCloudPasteRefused(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFake(t))

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: pasteMissingCopy, Tone: form.ToneFailed}, d.status)

	// tests lists the addresses and what the status line says of them.
	tests := []struct {
		address, want string
	}{
		{address: "https://example.com/callback?code=x&state=y", want: notRedirectCopy},
		{address: d.prompt.Redirect + "?code=x&state=other", want: otherSignInCopy},
	}

	for _, tt := range tests {
		d.address.Wipe()
		d.Paste(tt.address)

		paste, _ := d.Key(keymap.Enter, "")
		require.NotNil(t, paste)

		d.Land(paste())
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status, tt.address)
		assert.Equal(t, phaseAuthorize, d.phase, "the wait goes on")
	}

	d.Paste("x")
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status, "an edit clears the failure")
}

// TestSoundCloudSignInStops covers a sign-in the user refuses: the dialog goes back to the form
// with the fields kept and the focus on Add source, says why with a status line, and stops
// listening.
func TestSoundCloudSignInStops(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	adder.Fake.Change(func(opts *soundcloudtest.Options) { opts.Deny = true })

	d, wait := startedDialog(t, adder)
	redirect := d.prompt.Redirect

	_, closed, _ := d.Land(designtest.ApprovedWait(t, adder.Fake, d.prompt.URL, wait))
	require.False(t, closed)
	assert.Equal(t, phaseForm, d.phase)
	assert.Equal(t, form.Status{Text: deniedCopy, Tone: form.ToneFailed}, d.status)
	assert.Equal(t, addControl, d.focus.At)
	assert.Equal(t, soundcloudtest.ClientID, d.id.Text(), "the fields keep what was typed")
	assert.Equal(t, soundcloudtest.ClientSecret, d.secret.Text())
	assert.False(t, designtest.Listening(t, redirect))
}

// TestSoundCloudFailure covers the status lines of the failures the dialog words itself, and the
// rest as [status.Failed] words them.
func TestSoundCloudFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{err: oauth.ErrNotRedirect, want: notRedirectCopy},
		{err: oauth.ErrState, want: otherSignInCopy},
		{err: oauth.ErrNoCode, want: otherSignInCopy},
		{err: oauth.ErrDenied, want: deniedCopy},
		{err: fmt.Errorf("trade: %w", oauth.ErrInvalidClient), want: wrongAppCopy},
		{err: oauth.ErrCodeRefused, want: codeRefusedCopy},
		{err: soundcloud.ErrRateLimited, want: limitedCopy},
		{err: errors.New("network down"), want: "Network down"},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, failure(tt.err), tt.err.Error())
	}

	assert.Equal(t, "127.0.0.1:8765", redirectHost(soundcloud.RedirectURI))
	assert.Equal(t, "::bad", redirectHost("::bad"))
}

// TestSoundCloudSignInAgain covers signing in to a source again: the dialog opens on the wait,
// reading Connecting… until the sign-in starts with the app the source keeps, and the approval
// keeps it for the source and closes the dialog. A start that fails says why.
func TestSoundCloudSignInAgain(t *testing.T) {
	t.Parallel()

	adder := newFake(t)
	src := boardSource()
	d := NewSignIn(deps(t, adder), src)
	t.Cleanup(d.Release)

	assert.Equal(t, "Sign in to SoundCloud", d.title)

	start := d.Open()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	wait, _, _ := d.Land(start())
	require.NotNil(t, wait)
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status)

	msg, ok := designtest.ApprovedWait(t, adder.Fake, d.prompt.URL, wait).(AddedMsg)
	require.True(t, ok)
	assert.True(t, msg.Relinked)

	_, closed, _ := d.Land(msg)
	assert.True(t, closed)
	assert.Contains(t, adder.Called(), "relink "+boardSoundCloudKey)

	failing := newFake(t)
	failing.StartErr = errors.New("no app")
	again := NewSignIn(deps(t, failing), src)

	_, closed, _ = again.Land(again.Open()())
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "No app", Tone: form.ToneFailed}, again.status, "a sign-in again keeps its step")
}
