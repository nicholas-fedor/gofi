// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link/mocks"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// heldFlow is a sign-in that shows the boards' page and records whether it was closed.
type heldFlow struct {
	// closed reports whether the flow was closed.
	closed atomic.Bool
}

// closingOnce is a sign-in that records its close.
type closingOnce struct {
	signin.Flow

	// closed reports whether the flow was closed.
	closed *atomic.Bool
}

// errFake is a failure the tests give the linker.
var errFake = errors.New("fake failure")

// Close records the close.
//
// Returns:
//   - error: always nil.
func (f *heldFlow) Close() error {
	f.closed.Store(true)

	return nil
}

// Next returns the page where the user allows gofi, which is the board's service page.
//
// Returns:
//   - signin.Step: the page.
//   - error: always nil.
func (*heldFlow) Next(context.Context) (signin.Step, error) {
	return signin.Prompt{Listening: nil, Paste: nil, Code: "", URL: settings.BoardPage, Redirect: "", Expires: 0}, nil
}

// Close records the close.
//
// Returns:
//   - error: the flow's.
func (f closingOnce) Close() error {
	f.closed.Store(true)

	return f.Flow.Close()
}

// opened opens the dialog over linker through its spec with its calls run at once under the test's
// context.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//
// Returns:
//   - *account.Dialog: the dialog.
func opened(t *testing.T, linker link.Linker) *account.Dialog {
	t.Helper()

	rt := &dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}
	d, _ := designtest.Opened(t, lastfmdialog.Spec(linker), rt, ask.LinkScrobbleMsg{Service: scrobble.Lastfm})

	linked, ok := d.(*account.Dialog)
	require.True(t, ok, "the account dialog runs Link Last.fm")

	return linked
}

// typeAccount types the API account into the dialog's fields.
//
// Parameters:
//   - d: the dialog.
func typeAccount(d *account.Dialog) {
	account := settings.LastfmAccount()

	d.Paste(account.Key)
	d.Key(keymap.NextFocus, "")
	d.Paste(account.Secret)
}

// drawnLastfm draws the Link Last.fm dialog over the area above the 120x36 player and returns
// its plain rows.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - []string: the rows.
func drawnLastfm(t *testing.T, d *account.Dialog) []string {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(designtest.DialogArea().Width, designtest.DialogArea().Height, pal.Base)
	area := designtest.DialogArea()
	d.Draw(cv, &area, pal)

	return strings.Split(designtest.CaretPlain(cv), "\n")
}

// waiting returns the dialog over linker with its sign-in started, waiting for the user to allow
// gofi, and the wait's command, which the test runs when it chooses.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//
// Returns:
//   - *account.Dialog: the dialog.
//   - tea.Cmd: the wait's command.
func waiting(t *testing.T, linker link.Linker) (*account.Dialog, tea.Cmd) {
	t.Helper()

	d := opened(t, linker)
	t.Cleanup(d.Release)

	typeAccount(d)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)

	return d, wait
}

// TestLinks covers linking Last.fm:
//   - the API account, typed masked, leaves its fields as the sign-in starts.
//   - the page where the user allows gofi shows while the wait runs.
//   - Copy link puts the page on the clipboard.
//   - the linked account shows with Done, which closes the dialog.
func TestLinks(t *testing.T) {
	t.Parallel()

	typed := settings.LastfmAccount()
	flow := &heldFlow{closed: atomic.Bool{}}
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount,
		mock.MatchedBy(func(in *signin.Inputs) bool {
			return in.Secrets[scrobble.FieldAPIKey].Reveal() == typed.Key &&
				in.Secrets[scrobble.FieldSharedSecret].Reveal() == typed.Secret
		})).Return(flow, nil).Once()
	linker.EXPECT().Link(mock.Anything, scrobble.Lastfm, flow).Return(settings.BoardUser, nil).Once()

	d := opened(t, linker)
	typeAccount(d)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.NotContains(t, strings.Join(drawnLastfm(t, d), "\n"), style.GlyphMask, "the API account left its fields")

	again, _ := d.Click(designtest.Control(t, d, box.ContinueCopy))
	assert.Nil(t, again, "one start at a time")
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))

	wait, _, ok := d.Land(cmd())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, designtest.StatusLine(t, d))
	assert.Equal(t, designtest.Control(t, d, signindialog.CopyLinkCopy), designtest.Focused(t, d))

	d.Paste("ignored")
	assert.NotContains(t, strings.Join(drawnLastfm(t, d), "\n"), "ignored", "no field takes keys while the sign-in waits")

	copied, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, copied)
	asked, isCopy := copied().(ask.CopyMsg)
	require.True(t, isCopy, "Copy link asks the TUI to copy")
	assert.Contains(t, asked.Text, settings.BoardPage, "the clipboard gets the page")

	told, closed, ok := d.Land(wait())
	require.True(t, ok)
	assert.False(t, closed)
	assert.Equal(t, ask.LinkedMsg{}, told())
	assert.Equal(t, form.Status{Text: "Linked as nick", Tone: form.ToneDone}, designtest.StatusLine(t, d))
	assert.True(t, flow.closed.Load(), "the sign-in is dropped once it is stored")
	assert.Equal(t, 0, designtest.Control(t, d, "Done"))

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Done closes the dialog")

	_, closed = d.Click(designtest.Control(t, d, "Done"))
	assert.True(t, closed, "a click on Done closes the dialog")
}

// TestDialogKey covers the dialog's keys:
//   - Cancel and esc close the dialog in each step.
//   - a paste and an edit clear the status.
//   - enter moves the focus from the API key to the shared secret.
//   - the fields, the wait, and the sign-in are dropped as the dialog closes.
func TestDialogKey(t *testing.T) {
	t.Parallel()

	d := opened(t, mocks.NewMockLinker(t))
	d.Click(designtest.Control(t, d, box.ContinueCopy))
	require.Equal(t, form.ToneFailed, designtest.StatusLine(t, d).Tone)

	d.Click(designtest.Control(t, d, "API key"))
	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, designtest.StatusLine(t, d).Tone)

	d.Key(keymap.Enter, "")
	assert.Equal(t, designtest.Control(t, d, "Shared secret"), designtest.Focused(t, d), "enter moves on from the API key")

	_, closed := d.Click(designtest.Control(t, d, box.CancelCopy))
	assert.True(t, closed)

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed)

	flow := &heldFlow{closed: atomic.Bool{}}
	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount, mock.Anything).
		Return(flow, nil).Once()

	held, _ := waiting(t, linker)

	_, closed = held.Key("down", "")
	assert.False(t, closed)
	assert.Equal(t, designtest.Control(t, held, box.CancelCopy), designtest.Focused(t, held))

	_, closed = held.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the waiting dialog")

	held.Release()
	assert.True(t, flow.closed.Load())
}

// TestStartFails covers the form refusing an empty field. It also covers a refused API account
// going back to the form to say so, with the focus on the API key.
func TestStartFails(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount, mock.Anything).
		Return(nil, fmt.Errorf("%w: Invalid API key", lastfm.ErrSignIn)).Once()

	d := opened(t, linker)

	d.Click(designtest.Control(t, d, box.ContinueCopy))
	assert.Equal(t, form.Status{Text: "Enter the API key", Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, "API key"))
	d.Paste("k-wrong")
	d.Click(designtest.Control(t, d, box.ContinueCopy))
	assert.Equal(t, form.Status{Text: "Enter the shared secret", Tone: form.ToneFailed}, designtest.StatusLine(t, d))

	d.Click(designtest.Control(t, d, "Shared secret"))
	d.Paste("s-wrong")

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	again, _, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.Nil(t, again)
	assert.Contains(t, drawnLastfm(t, d)[9], "Create an API account", "the form shows again")
	assert.Equal(t, form.Status{Text: "Wrong API key or shared secret", Tone: form.ToneFailed}, designtest.StatusLine(t, d))
	assert.Equal(t, designtest.Control(t, d, "API key"), designtest.Focused(t, d))
}

// TestWaitEnds covers the wait ending without a link:
//   - the user does not allow gofi in time.
//   - another failure says what failed.
//   - a wait the dialog stopped itself changes nothing.
//
// The page stays, with Copy link and Cancel.
func TestWaitEnds(t *testing.T) {
	t.Parallel()

	// tests lists the wait's failures and the status line each leaves.
	tests := []struct {
		name string
		err  error
		want form.Status
	}{
		{"not allowed", lastfm.ErrNotAllowed, form.Status{Text: "Last.fm did not allow gofi in time", Tone: form.ToneFailed}},
		{"timed out", context.DeadlineExceeded, form.Status{Text: "Last.fm did not allow gofi in time", Tone: form.ToneFailed}},
		{"failed", errFake, form.Status{Text: "Fake failure", Tone: form.ToneFailed}},
		{"stopped", context.Canceled, form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			linker := settings.NewLastfm()
			linker.WaitErr = tt.err

			d, wait := waiting(t, linker)

			told, closed, ok := d.Land(wait())
			require.True(t, ok)
			assert.False(t, closed)
			assert.Nil(t, told)
			assert.Equal(t, tt.want, designtest.StatusLine(t, d))
			assert.Contains(t, drawnLastfm(t, d)[12], "Open last.fm/api/auth", "the page stays")
		})
	}
}

// TestStartShowsNoPage covers a sign-in whose first step shows no page, which fails the start and
// closes the flow.
func TestStartShowsNoPage(t *testing.T) {
	t.Parallel()

	closed := atomic.Bool{}
	flow := closingOnce{Flow: signin.Once(func(context.Context) (signin.Result, error) {
		return signin.Result{}, nil
	}), closed: &closed}

	linker := mocks.NewMockLinker(t)
	linker.EXPECT().Begin(mock.Anything, scrobble.Lastfm, scrobble.MethodAPIAccount, mock.Anything).
		Return(flow, nil).Once()

	d := opened(t, linker)
	typeAccount(d)

	cmd, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	_, _, ok := d.Land(cmd())
	require.True(t, ok)
	assert.Equal(t, form.ToneFailed, designtest.StatusLine(t, d).Tone)
	assert.True(t, closed.Load(), "the flow is closed")
	assert.Contains(t, drawnLastfm(t, d)[9], "Create an API account", "the form shows again")
}

// TestStopsTheWait covers closing the dialog stopping the wait it runs.
func TestStopsTheWait(t *testing.T) {
	t.Parallel()

	held := settings.NewLastfm()
	held.Hold = true

	d, wait := waiting(t, held)

	done := make(chan tea.Msg, 1)

	go func() { done <- wait() }()

	d.Release()

	ended, ok := (<-done).(account.Ended)
	require.True(t, ok)

	_, err := ended.End()
	require.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, err.Error(), "canceled")
}
