// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// handedOver runs the dialog's add or save, which must hand over to the secrets store, and
// returns the ask.
func handedOver(t *testing.T, d *Dialog) SecretsMsg {
	t.Helper()

	handover, closed := land(t, d, ytSubmit(d))
	require.False(t, closed)
	require.NotNil(t, handover)

	msg, ok := handover().(SecretsMsg)
	require.True(t, ok)

	return msg
}

// TestServes covers which dialogs open. None open without the accounts. A kind that shows its
// fields opens with them. YouTube, whose form checks yt-dlp, opens only with the tools too.
func TestServes(t *testing.T) {
	t.Parallel()

	youTube, subsonic := YouTube(), Subsonic()
	none := deps(t, nil)
	none.Accounts = nil
	accts := deps(t, accounts.NewAccounts(t))

	assert.False(t, none.Serves(&subsonic))
	assert.True(t, accts.Serves(&subsonic))
	assert.False(t, accts.Serves(&youTube), "no tools to check yt-dlp with")

	accts.Tools = Tools{
		Probe:    func(context.Context) toolchain.Toolchain { return accounts.BoardToolchain() },
		Browsers: func(context.Context) ([]browsers.Found, error) { return nil, nil },
	}
	assert.True(t, accts.Serves(&youTube))
}

// TestHandOver covers a call of a kind with no form of its own whose secrets store is closed: the
// dialog hands over with nothing held and a blank status line, and opens again empty for an add.
func TestHandOver(t *testing.T) {
	t.Parallel()

	fake := accounts.NewSubsonic()
	fake.AddErr = fmt.Errorf("keep the password: %w", secrets.ErrLocked)

	d := filledDialog(t, subsonicOver(t, fake))

	add, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)

	handover, closed := land(t, d, add)
	require.False(t, closed)
	require.NotNil(t, handover)

	msg, ok := handover().(SecretsMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, secrets.ErrLocked)
	assert.Nil(t, msg.held)
	assert.Empty(t, msg.Key)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	again := Reopen(deps(t, subsonicOver(t, fake)), &msg, nil)
	assert.Equal(t, modeAdd, again.mode)
	assert.True(t, again.input(signin.FieldPassword).Empty(), "no secret comes back")
}

// TestDrawOverWithoutForm covers a dialog with no form of its own, or whose code shows alone,
// which draws nothing over itself.
func TestDrawOverWithoutForm(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	before := cv.Plain()

	d := New(deps(t, accounts.NewAccounts(t)), Subsonic())
	d.DrawOver(cv, &area, &area, pal)
	assert.Equal(t, before, cv.Plain())

	code := youtubeCodeBoard(t)
	f, ok := code.own.(*youTubeForm)
	require.True(t, ok)

	f.cookies, f.menu = true, pickerMenu{control: browserControl, cursor: 0, open: true}
	code.DrawOver(cv, &area, &area, pal)
	assert.Equal(t, before, cv.Plain(), "an open menu hides while the code shows")
	assert.Equal(t, youtubelogin.ModeBoth, f.mode())
}

// TestYouTubeEditAlone covers an edit's Google code, which shows alone in the edit's dialog. The
// dialog is titled Edit and the source's name. It shows Copy link and Cancel, and no Name field or
// Save.
func TestYouTubeEditAlone(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	adder.Hold = true

	d, f := ytEdit(t, adder, boardCookiesLogin())
	f.check(googleControl)
	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

	_, _ = land(t, d, ytSubmit(d))
	require.True(t, d.alone())

	assert.Equal(t, 0, d.offset(), "the name hides while the code shows")
	assert.Equal(t, -1, d.Control(NameControl))
	assert.Nil(t, d.field())
	assert.Equal(t, []string{CopyControl, CancelControl}, d.buttons())

	frame := drawn(t, d).Plain()
	assert.Contains(t, frame, "╭─ Edit YouTube")
	assert.Contains(t, frame, "Go to www.google.com/device and enter:")
	assert.Contains(t, frame, googletest.UserCode)
	assert.NotContains(t, frame, form.NameCopy)
}

// TestYouTubeGoogleFails covers the failures of a Google account's add. Each goes back to the form
// with its fields kept and the focus on Add source. One is a client Google refuses at the start.
// The others come during the wait: a sign-in the user denied, an API the project has not enabled
// and a project over its quota.
func TestYouTubeGoogleFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		start error
		wait  error
		name  string
		want  string
	}{
		{
			name: "client", start: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient),
			want: "Wrong client, or not the TVs and Limited Input type",
		},
		{name: "denied", wait: google.ErrDenied, want: "The Google account denied access"},
		{
			name: "api", wait: fmt.Errorf("read the channel: %w", google.ErrAPIDisabled),
			want: "Enable the YouTube Data API v3 in the Cloud project",
		},
		{name: "quota", wait: google.ErrQuota, want: "The Cloud project used up its YouTube quota for today"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr, adder.Err = tt.start, tt.wait

			d, f := ytAdd(t, adder, youtubelogin.ModeGoogle)
			f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

			wait, _ := land(t, d, ytSubmit(d))
			if tt.wait != nil {
				batch, ok := wait().(tea.BatchMsg)
				require.True(t, ok)

				_, closed := land(t, d, batch[0])
				require.False(t, closed)
			}

			assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status)
			assert.True(t, d.ownShows())
			assert.Equal(t, addControl, f.focus)
			assert.Equal(t, accounts.BoardClientSecret, f.clientSecret.Text(), "the fields stay for another try")
		})
	}
}

// TestYouTubeCountdown covers the code's countdown. Each tick moves it on while the code is
// valid. Once it runs out, the wait stops and the form says so with the focus on Add source. A
// later tick then does nothing.
func TestYouTubeCountdown(t *testing.T) {
	t.Parallel()

	now := designtest.Now()
	adder := newFakeYouTube(t)
	adder.Hold = true

	clocked := ytDeps(t, adder, youtubelogin.Login{})
	clocked.Now = func() time.Time { return now }

	d := New(clocked, YouTube())
	t.Cleanup(d.Release)

	f, ok := d.own.(*youTubeForm)
	require.True(t, ok)

	f.google = true
	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

	_, _ = land(t, d, ytSubmit(d))
	require.True(t, d.alone())

	tick := tickMsg{owner: d, gen: d.gen}

	next, _, ok := d.Land(tick)
	require.True(t, ok)
	assert.NotNil(t, next, "the countdown moves on")

	now = d.expires

	next, _, ok = d.Land(tick)
	require.True(t, ok)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.status)
	assert.True(t, d.ownShows())
	assert.Equal(t, addControl, f.focus)
	assert.Nil(t, d.cancel, "the wait stopped")

	next, _, ok = d.Land(tick)
	require.True(t, ok)
	assert.Nil(t, next, "a tick after the wait does nothing")
}

// TestYouTubeGoogleNoKeyring covers a Google account's add while no secrets store answers, or
// the secrets file is locked. The dialog hands over to the flow that opens the store, with what
// its form held. That flow opens the dialog again on the Google account. An edit that turns the
// Google account on opens its Edit dialog again with the row checked, and one that turns it off
// opens its Edit dialog again as the source is.
func TestYouTubeGoogleNoKeyring(t *testing.T) {
	t.Parallel()

	for _, cause := range []error{secrets.ErrUnavailable, secrets.ErrLocked, secrets.ErrNoFile} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr = fmt.Errorf("open secrets: %w", cause)

			d, f := ytAdd(t, adder, youtubelogin.ModeGoogle)
			f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

			msg := handedOver(t, d)
			require.ErrorIs(t, msg.Err, cause)
			assert.Empty(t, msg.Key)
			assert.Equal(t, modeAdd, msg.mode)
			assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
			assert.Equal(t, &youTubeHeld{
				clientID: secrets.New(accounts.BoardClientID), choice: browsers.Cookies{Browser: "firefox", Profile: ""},
				cookies: false, google: true,
			}, msg.held, "the ask carries the form but its secret")

			on, onForm := ytEdit(t, adder, boardCookiesLogin())
			onForm.check(googleControl)
			onForm.clientID = form.NewInput(accounts.BoardClientID)
			onForm.clientSecret = form.NewInput(accounts.BoardClientSecret)

			msg = handedOver(t, on)
			assert.Equal(t, accounts.YouTubeKey, msg.Key)
			assert.Equal(t, modeEdit, msg.mode)

			held, ok := msg.held.(*youTubeHeld)
			require.True(t, ok)
			assert.True(t, held.google, "the edit opens again on the Google account")

			adder.Err = adder.StartErr
			off, offForm := ytEdit(t, adder, youtubelogin.Login{Cookies: nil, Channel: "nick", Google: true})
			offForm.toggle(googleControl)

			msg = handedOver(t, off)
			held, ok = msg.held.(*youTubeHeld)
			require.True(t, ok)
			assert.False(t, held.google, "the edit opens again as the source is")
		})
	}
}

// TestYouTubeCodeKeys covers the keys and clicks while the code shows alone. Enter on Copy link
// copies Google's device page with its scheme. Other keys change nothing. Cancel closes the dialog
// by key and by click.
func TestYouTubeCodeKeys(t *testing.T) {
	t.Parallel()

	d := youtubeCodeBoard(t)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, tea.SetClipboard("https://www.google.com/device")(), cmd())

	designtest.Keys(t, d, keymap.Space, "a")
	assert.True(t, d.alone())

	copied, closed := d.Click(d.Control(CopyControl))
	assert.False(t, closed)
	assert.NotNil(t, copied)

	cmd, closed = d.Click(addControl)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(d.Control(CancelControl))
	assert.True(t, closed)

	esc := youtubeCodeBoard(t)
	_, closed = esc.Key(keymap.Esc, "")
	assert.True(t, closed)
}

// TestYouTubeStaleOutcomes covers outcomes the dialog stopped waiting for: another dialog's check
// of yt-dlp, an add of an earlier call, and the end of a wait the dialog stopped itself.
func TestYouTubeStaleOutcomes(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)
	other, _ := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	_, _, ok := d.Land(probedMsg{owner: other.own, tools: accounts.BoardToolchain()})
	assert.False(t, ok)
	assert.Equal(t, checkingYtdlpCopy, f.probe.Text)

	add := ytSubmit(d)
	require.NotNil(t, add)

	stale := signindialog.ServerAddedMsg{Err: nil, Owner: d, Gen: d.gen - 1, Albums: signindialog.NoCount}

	_, closed, ok := d.Land(stale)
	assert.True(t, ok, "the dialog's own outcome")
	assert.False(t, closed, "of a call it no longer waits for")

	canceled := signindialog.ServerAddedMsg{Err: context.Canceled, Owner: d, Gen: d.gen, Albums: signindialog.NoCount}

	next, closed, ok := d.Land(canceled)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status,
		"a wait it stopped says nothing")
}
