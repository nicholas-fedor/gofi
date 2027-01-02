// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"fmt"
	"net"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestPasteStart covers Add source starting the sign-in once, with the app as typed. A second press
// while the start runs starts nothing. The started sign-in shows the wait with the address field in
// focus and the fields kept.
func TestPasteStart(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d := soundcloudForm(t, adder)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight starts nothing more")

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.True(t, d.paste.Shown())
	assert.Equal(t, d.control(pasteControl), d.focus.At)
	assert.Equal(t, soundcloudtest.ClientSecret, d.inputs.Input(signin.FieldClientSecret).Text(),
		"the fields keep what was typed")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID}, adder.Called())
}

// TestPasteWins covers the race of the wait and the paste.
//
// With the wait for the browser running, a pasted address reads Adding… and approves the sign-in.
// The wait then ends at once without trading the code again. The source is added once, and the
// dialog closes.
func TestPasteWins(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d, wait := soundcloudStarted(t, adder)

	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status)

	waited := designtest.Started(wait)

	d.Paste(adder.Fake.Approve(t, d.paste.Prompt().URL))

	paste, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, paste)

	follow, closed, ok := d.Land(paste())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, follow, "the running wait adds the source")
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)

	_, closed, ok = d.Land(waited())
	require.True(t, ok)
	assert.True(t, closed, "the add closes the dialog")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called(), "the source is added once")
}

// TestPasteAfterWait covers a paste that approves the sign-in after the wait ended, for which the
// dialog starts the wait again, which ends at once and adds the source.
func TestPasteAfterWait(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d, _ := soundcloudStarted(t, adder)

	d.pending.Cancel()
	d.Paste(adder.Fake.Approve(t, d.paste.Prompt().URL))

	paste, _ := d.Key(keymap.Enter, "")

	add, _, _ := d.Land(paste())
	require.NotNil(t, add, "the paste starts the add")

	_, closed, _ := d.Land(add())
	assert.True(t, closed)
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
}

// TestBrowserApproves covers the browser coming back to gofi's listener. The wait trades the code
// and the source is added, with nothing pasted.
func TestBrowserApproves(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d, wait := soundcloudStarted(t, adder)

	_, closed, ok := d.Land(accounts.ApprovedWait(t, adder.Fake, d.paste.Prompt().URL, wait))
	require.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
}

// TestNoListener covers a redirect address another program holds, for which the wait says gofi
// cannot listen there, and the pasted address still signs in.
func TestNoListener(t *testing.T) {
	t.Parallel()

	var config net.ListenConfig

	taken, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	adder := newSoundCloud(t)
	adder.Listen = taken.Addr().String()

	d, wait := soundcloudStarted(t, adder)
	require.Error(t, d.paste.Prompt().Listening)
	assert.Equal(t, form.Status{
		Text: "Cannot listen on " + adder.Listen + " · paste the address", Tone: form.ToneWarn,
	}, d.status)

	waited := designtest.Started(wait)

	d.Paste(adder.Fake.Approve(t, d.paste.Prompt().URL))

	paste, _ := d.Key(keymap.Enter, "")
	d.Land(paste())

	_, closed, _ := d.Land(waited())
	assert.True(t, closed, "the paste signs in without the listener")
}

// TestPasteCancelCloses covers the ways the dialog closes, which stop the listener. Cancel and esc
// release the dialog, whose sign-in stops listening. A start that lands after its dialog closed
// stops listening at once.
func TestPasteCancelCloses(t *testing.T) {
	t.Parallel()

	for _, key := range []string{keymap.Esc, keymap.Enter} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			d, _ := soundcloudStarted(t, newSoundCloud(t))
			redirect := d.paste.Prompt().Redirect
			require.True(t, accounts.Listening(t, redirect))

			d.focus.At = d.control(cancelControl)

			_, closed := d.Key(key, "")
			require.True(t, closed)

			d.Release()
			assert.False(t, accounts.Listening(t, redirect), "the listener stops as the dialog closes")
			assert.Nil(t, d.pending.Flow())
		})
	}

	d := soundcloudForm(t, newSoundCloud(t))
	start, _ := d.Key(keymap.Enter, "")

	d.Release()

	started, ok := start().(call.StartedMsg)
	require.True(t, ok)
	require.NotNil(t, started.Flow)
	assert.True(t, call.Stray(started, nil), "the start is an account dialog's")
	assert.False(t, accounts.Listening(t, started.Prompt.Redirect), "a start for a closed dialog stops listening")
}

// TestStopStrayStart covers the starts [call.Stray] takes. One whose dialog still shows is left to
// it, and any other message is not a start.
func TestStopStrayStart(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))
	redirect := d.paste.Prompt().Redirect

	assert.True(t, call.Stray(call.StartedMsg{
		Err: nil, Flow: d.pending.Flow(), Owner: d, Name: "", Prompt: d.paste.Prompt(), Gen: d.gen,
	}, d))
	assert.True(t, accounts.Listening(t, redirect), "the dialog that shows takes its own start")
	assert.False(t, call.Stray(tea.QuitMsg{}, d))
}

// TestPasteRefused covers the pastes the wait refuses in place. Those are an empty field, an
// address that is not the redirect address, and one of another sign-in. Each shows the reason while
// the wait goes on.
func TestPasteRefused(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Paste the address your browser opened", Tone: form.ToneFailed}, d.status)

	// tests lists the addresses and what the status line says of them.
	tests := []struct {
		address, want string
	}{
		{address: "https://example.com/callback?code=x&state=y", want: "That is not the redirect address"},
		{address: d.paste.Prompt().Redirect + "?code=x&state=other", want: "That address is not from this sign-in"},
	}

	for _, tt := range tests {
		d.paste.Address().Wipe()
		d.Paste(tt.address)

		paste, _ := d.Key(keymap.Enter, "")
		require.NotNil(t, paste)

		d.Land(paste())
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status, tt.address)
		assert.True(t, d.paste.Shown(), "the wait goes on")
	}

	d.Paste("x")
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status, "an edit clears the failure")
}

// TestPasteSignInStops covers a sign-in the user refuses. The dialog goes back to the form with
// the fields kept and the focus on Add source. It says why with a status line and stops listening.
func TestPasteSignInStops(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	adder.Fake.Change(func(opts *soundcloudtest.Options) { opts.Deny = true })

	d, wait := soundcloudStarted(t, adder)
	redirect := d.paste.Prompt().Redirect

	_, closed, _ := d.Land(accounts.ApprovedWait(t, adder.Fake, d.paste.Prompt().URL, wait))
	require.False(t, closed)
	assert.False(t, d.paste.Shown())
	assert.Equal(t, form.Status{Text: "The SoundCloud account denied access", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, d.control(actionControl), d.focus.At)
	assert.Equal(t, soundcloudtest.ClientID, d.inputs.Input(signin.FieldClientID).Text(), "the fields keep what was typed")
	assert.Equal(t, soundcloudtest.ClientSecret, d.inputs.Input(signin.FieldClientSecret).Text())
	assert.False(t, accounts.Listening(t, redirect))
}

// TestFailure covers the status lines of the failures SoundCloud's dialogs word themselves, and of
// the rest as [status.Failed] words them.
func TestFailure(t *testing.T) {
	t.Parallel()

	d := New(Deps{Accounts: nil, Run: nil}, named(t, gofiaccounts.KindSoundCloud))

	tests := []struct {
		err  error
		want string
		keep bool
	}{
		{err: signin.ErrBadRedirect, want: "That is not the redirect address", keep: true},
		{err: signin.ErrOtherSignIn, want: "That address is not from this sign-in", keep: true},
		{err: fmt.Errorf("paste: %w", signin.ErrOtherSignIn), want: "That address is not from this sign-in", keep: true},
		{err: signin.ErrDenied, want: "The SoundCloud account denied access", keep: false},
		{err: fmt.Errorf("trade: %w", signin.ErrInvalidClient), want: "Wrong client ID or client secret", keep: false},
		{err: signin.ErrCodeRefused, want: "SoundCloud refused the code · check the redirect URI", keep: false},
		{err: auth.ErrRateLimited, want: "SoundCloud is limiting this app for now", keep: false},
		{err: errors.New("network down"), want: "Network down", keep: false},
	}

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.kind.Failures.Word(tt.err), tt.err.Error())
		assert.Equal(t, tt.keep, d.kind.Failures.Keeps(tt.err), tt.err.Error())
	}
}

// TestPasteSignInAgain covers signing in to a source again.
//
// The dialog opens on the wait, which reads Connecting… until the sign-in starts with the app the
// source keeps. The approval keeps the new sign-in for the source and closes the dialog. A start
// that fails says why, and a sign-in again that fails keeps its wait.
func TestPasteSignInAgain(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d := newSignIn(deps(t, soundcloudOver(t, adder)), named(t, gofiaccounts.KindSoundCloud), boardSoundCloud())
	t.Cleanup(d.Release)

	assert.Equal(t, "Sign in to SoundCloud", d.title)

	start := d.open()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	wait, _, _ := d.Land(start())
	require.NotNil(t, wait)
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, d.status)

	msg, ok := accounts.ApprovedWait(t, adder.Fake, d.paste.Prompt().URL, wait).(ask.ServerAddedMsg)
	require.True(t, ok)
	assert.True(t, msg.Relinked)

	_, closed, _ := d.Land(msg)
	assert.True(t, closed)
	assert.Contains(t, adder.Called(), "relink "+accounts.SoundCloudKey)

	failing := newSoundCloud(t)
	failing.StartErr = errors.New("no app")
	again := newSignIn(deps(t, soundcloudOver(t, failing)), named(t, gofiaccounts.KindSoundCloud), boardSoundCloud())

	_, closed, _ = again.Land(again.open()())
	assert.False(t, closed)
	assert.Equal(t, form.Status{Text: "No app", Tone: form.ToneFailed}, again.status, "a sign-in again keeps its step")

	denied := newSoundCloud(t)
	denied.Fake.Change(func(opts *soundcloudtest.Options) { opts.Deny = true })

	kept := newSignIn(deps(t, soundcloudOver(t, denied)), named(t, gofiaccounts.KindSoundCloud), boardSoundCloud())
	t.Cleanup(kept.Release)

	wait, _, _ = kept.Land(kept.open()())
	require.NotNil(t, wait)

	_, closed, _ = kept.Land(accounts.ApprovedWait(t, denied.Fake, kept.paste.Prompt().URL, wait))
	assert.False(t, closed)
	assert.True(t, kept.paste.Shown(), "a sign-in again keeps its wait")
	assert.NotNil(t, kept.pending.Flow(), "a paste may still approve it")
	assert.Equal(t, form.Status{Text: "The SoundCloud account denied access", Tone: form.ToneFailed}, kept.status)
}
