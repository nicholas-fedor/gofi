// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	signinmocks "github.com/nicholas-fedor/gofi/internal/signin/mocks"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// errRefused is a server's refusal.
var errRefused = errors.New("refused")

// boardJellyfin returns the Jellyfin server the boards list, with its address and user.
//
// Returns:
//   - *ask.Source: the server.
func boardJellyfin() *ask.Source {
	return &ask.Source{
		Key: accounts.JellyfinKey, Name: "Jellyfin", URL: accounts.BoardJellyfinURL, User: "nick",
	}
}

// land hands the dialog the message a command delivers. It fails the test when it is not the
// dialog's, and returns the command and whether the dialog closed.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - cmd: the command.
//
// Returns:
//   - tea.Cmd: the dialog's next command.
//   - bool: whether the dialog closed.
func land(t *testing.T, d *Dialog, cmd tea.Cmd) (tea.Cmd, bool) {
	t.Helper()

	require.NotNil(t, cmd)

	next, closed, ok := d.Land(cmd())
	require.True(t, ok)

	return next, closed
}

// heldFlow is a sign-in whose first step shows its prompt, and whose wait for approval holds until
// its context ends.
type heldFlow struct {
	// prompt is the first step.
	prompt signin.Prompt
	// shown reports whether the prompt was handed out.
	shown bool
}

// Next hands out the prompt, then holds until ctx ends.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - signin.Step: the prompt.
//   - error: the cause of ctx, once the prompt was handed out.
func (f *heldFlow) Next(ctx context.Context) (signin.Step, error) {
	if !f.shown {
		f.shown = true

		return f.prompt, nil
	}

	<-ctx.Done()

	return nil, context.Cause(ctx)
}

// Close does nothing.
//
// Returns:
//   - error: always nil.
func (*heldFlow) Close() error {
	return nil
}

// TestCodeWaits covers how long an add waits for a code's approval.
//
// It waits while the code is valid, or five minutes for a Quick Connect code, for which the server
// gives no expiry. A wait that runs out reads as an expired code. The add takes the name the
// accounts manager gave as the sign-in started.
func TestCodeWaits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		expires time.Duration
		want    time.Duration
	}{
		{"quick connect", 0, 5 * time.Minute},
		{"expiring code", 50 * time.Millisecond, 50 * time.Millisecond},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			accts := mocks.NewMockAccounts(t)
			flow := &heldFlow{prompt: signin.Prompt{Code: "123456", Expires: tt.expires}, shown: false}

			accts.EXPECT().CheckNew(mock.Anything, gofiaccounts.KindJellyfin, "").Return("Den", nil).Once()
			accts.EXPECT().Begin(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(flow, nil).Once()
			accts.EXPECT().Add(mock.Anything, mock.Anything, "Den", mock.Anything).RunAndReturn(
				func(ctx context.Context, _, _ string, flow signin.Flow) (source.Connection, signin.Result, error) {
					deadline, ok := ctx.Deadline()
					assert.True(t, ok, "the wait has a bound")
					assert.InDelta(t, tt.want.Seconds(), time.Until(deadline).Seconds(), 1)

					if tt.expires == 0 {
						return source.Connection{}, signin.Result{}, errRefused
					}

					_, err := flow.Next(ctx)

					return source.Connection{}, signin.Result{}, err
				},
			).Once()

			d := New(deps(t, accts), named(t, gofiaccounts.KindJellyfin))
			d.Paste(accounts.BoardJellyfinURL)

			start, _ := d.Key(keymap.Enter, "")
			wait, _ := land(t, d, start)

			// A code that expires counts down beside its wait, which comes first.
			msg := wait()
			if batch, ok := msg.(tea.BatchMsg); ok {
				msg = batch[0]()
			}

			_, closed, ok := d.Land(msg)
			require.True(t, ok)
			assert.False(t, closed)

			if tt.expires > 0 {
				assert.Equal(t, status.CodeExpiredCopy, d.status.Text, "a wait that runs out reads as an expired code")
			}
		})
	}
}

// TestQuickConnect covers adding a Jellyfin server with Quick Connect.
//
// The address's enter starts the sign-in, whose code shows while it waits, with Copy code after Use
// password. The approval adds the server and closes the dialog, and a refused add says why.
func TestQuickConnect(t *testing.T) {
	t.Parallel()

	adder := accounts.NewJellyfin(t)
	d := New(deps(t, jellyfinOver(t, adder)), named(t, gofiaccounts.KindJellyfin))

	start, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, start, "no address, no start")
	assert.Equal(t, status.MissingCopy+"server URL", d.status.Text)

	d.Paste(accounts.BoardJellyfinURL)

	start, _ = d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	assert.Equal(t, accounts.BoardQuickCode, d.pending.Code())
	assert.Equal(t, "Waiting for approval in Jellyfin", d.status.Text)
	assert.Contains(t, drawn(t, d).Plain(), "Waiting for approval in Jellyfin")
	assert.Equal(t, -1, d.control(actionControl), "an add that waits on a code has no action button")
	assert.Equal(t, []string{switchControl, copyCodeControl, cancelControl}, d.buttons())

	copied, closed := d.Click(d.control(copyCodeControl))
	require.NotNil(t, copied)
	assert.False(t, closed)
	assert.Equal(t, ask.CopyMsg{Text: accounts.BoardQuickCode}, copied())

	_, closed = land(t, d, wait)
	assert.True(t, closed)
	assert.Equal(t, []string{"start", "add"}, adder.Calls)

	refused := accounts.NewJellyfin(t)
	refused.Err = errRefused
	d = New(deps(t, jellyfinOver(t, refused)), named(t, gofiaccounts.KindJellyfin))
	d.Paste(accounts.BoardJellyfinURL)

	start, _ = d.Key(keymap.Enter, "")
	wait, _ = land(t, d, start)
	_, closed = land(t, d, wait)
	assert.False(t, closed)
	assert.Equal(t, form.ToneFailed, d.status.Tone)
	assert.Empty(t, d.pending.Code(), "a failure stops the wait")
}

// TestQuickConnectStops covers the wait for approval stopping. A changed address drops the code and
// the outcome of its wait, and closing the dialog stops it.
func TestQuickConnectStops(t *testing.T) {
	t.Parallel()

	adder := accounts.NewJellyfin(t)
	adder.Hold = true
	d := New(deps(t, jellyfinOver(t, adder)), named(t, gofiaccounts.KindJellyfin))
	d.Paste(accounts.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	require.NotEmpty(t, d.pending.Code())

	d.Key("x", "x")
	assert.Empty(t, d.pending.Code(), "the address changed")
	assert.Equal(t, -1, d.control(copyCodeControl), "no code, no Copy code")

	_, _, ok := d.Land(wait())
	assert.True(t, ok)
	assert.Empty(t, d.status.Text, "the stopped wait changes nothing")

	start, _ = d.Key(keymap.Enter, "")
	_, _ = land(t, d, start)
	require.NotEmpty(t, d.pending.Code())

	d.Release()
	assert.Empty(t, d.pending.Code())
}

// TestSwitchMethod covers Use password and Quick Connect. The password method shows the user and
// the password with the focus on the user, and adds with them, and switching back wipes the
// password.
func TestSwitchMethod(t *testing.T) {
	t.Parallel()

	adder := accounts.NewJellyfin(t)
	d := New(deps(t, jellyfinOver(t, adder)), named(t, gofiaccounts.KindJellyfin))
	d.Paste(accounts.BoardJellyfinURL)

	d.Click(d.control(switchControl))
	assert.Equal(t, d.control(signin.FieldUser), designtest.Focused(t, d))
	assert.Equal(t, -1, d.control(testControl), "the switch stands where Test does")

	d.Paste("nick")
	d.Key(keymap.Enter, "")
	d.Paste("secret")

	add, _ := d.Key(keymap.Enter, "")
	_, closed := land(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, []string{"password nick secret", "add"}, adder.Calls)

	d = New(deps(t, jellyfinOver(t, adder)), named(t, gofiaccounts.KindJellyfin))
	d.Click(d.control(switchControl))
	d.Click(d.control(signin.FieldPassword))
	d.Paste("secret")
	d.Click(d.control(switchControl))
	assert.Equal(t, d.control(signin.FieldURL), designtest.Focused(t, d))
	assert.True(t, d.inputs.Input(signin.FieldPassword).Empty(), "Quick Connect asks no password")
}

// TestJellyfinEdit covers editing a Jellyfin server. Save keeps the token and refuses a new user
// without a new sign-in. A password signs in again as its user, and Quick Connect signs in again
// before the edit.
func TestJellyfinEdit(t *testing.T) {
	t.Parallel()

	editor := accounts.NewJellyfin(t)
	d := newEdit(deps(t, jellyfinOver(t, editor)), named(t, gofiaccounts.KindJellyfin), boardJellyfin())

	save, closed := d.Click(d.control(actionControl))
	assert.False(t, closed)

	_, closed = land(t, d, save)
	assert.True(t, closed)
	assert.Equal(t, []string{"edit " + accounts.JellyfinKey + " Jellyfin"}, editor.Calls)

	d = newEdit(deps(t, jellyfinOver(t, editor)), named(t, gofiaccounts.KindJellyfin), boardJellyfin())
	d.Click(d.control(switchControl))
	d.Click(d.control(signin.FieldUser))
	d.Key("x", "x")

	refused, _ := d.Click(d.control(actionControl))
	assert.Nil(t, refused)
	assert.Equal(t, status.NewUserSignsInCopy, d.status.Text)

	d.Click(d.control(signin.FieldPassword))
	d.Paste("secret")

	edit, _ := d.Click(d.control(actionControl))
	assert.Equal(t, status.ConnectingCopy, d.status.Text)

	_, closed = land(t, d, edit)
	assert.True(t, closed)
	assert.Contains(t, editor.Calls, "edit-password "+accounts.JellyfinKey+" nickx secret")

	d = newEdit(deps(t, jellyfinOver(t, editor)), named(t, gofiaccounts.KindJellyfin), boardJellyfin())
	d.Click(d.control(signin.FieldURL))

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	_, closed = land(t, d, wait)
	assert.True(t, closed)
	assert.Contains(t, editor.Calls, "start-again "+accounts.JellyfinKey)
	assert.Contains(t, editor.Calls, "edit-quick "+accounts.JellyfinKey)
}

// TestJellyfinSignIn covers signing in to a Jellyfin server again, for which the dialog opens on
// Quick Connect with the address filled in, and the approval signs in to the server it names.
func TestJellyfinSignIn(t *testing.T) {
	t.Parallel()

	adder := accounts.NewJellyfin(t)
	d := newSignIn(deps(t, jellyfinOver(t, adder)), named(t, gofiaccounts.KindJellyfin), boardJellyfin())
	assert.Equal(t, d.control(signin.FieldURL), designtest.Focused(t, d))

	start, _ := d.Key(keymap.Enter, "")
	wait, _ := land(t, d, start)
	_, closed := land(t, d, wait)
	assert.True(t, closed)
	assert.Equal(t, []string{"start-again " + accounts.JellyfinKey, "relink " + accounts.JellyfinKey}, adder.Calls)
}

// TestStartedWithoutPaste covers the start of a sign-in that waits for the browser whose first step
// gives no paste to approve it with. Its sign-in closes, and the start fails as one that needs the
// user, with the form kept.
func TestStartedWithoutPaste(t *testing.T) {
	t.Parallel()

	d := soundcloudForm(t, newSoundCloud(t))

	_, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)

	flow := signinmocks.NewMockFlow(t)
	flow.EXPECT().Close().Return(nil).Once()

	_, closed, ok := d.Land(call.StartedMsg{
		Err: nil, Flow: flow, Owner: d, Name: "SoundCloud 2", Prompt: signin.Prompt{URL: "https://soundcloud.example"},
		Gen: d.gen,
	})
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, d.kind.Failures.Word(signin.ErrNeedsUser), d.status)
	assert.False(t, d.paste.Shown(), "the form stays")
	assert.Nil(t, d.pending.Flow())
	assert.Empty(t, d.added)
}
