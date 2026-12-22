// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/code"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// handedOver runs the dialog's add or save, which must hand over to the secrets store, and returns
// the ask.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - secretsMsg: the ask.
func handedOver(t *testing.T, d *Dialog) secretsMsg {
	t.Helper()

	handover, closed := land(t, d, ytSubmit(d))
	require.False(t, closed)
	require.NotNil(t, handover)

	msg, ok := handover().(secretsMsg)
	require.True(t, ok)

	return msg
}

// TestServes covers which dialogs open. None open without the accounts. A kind that shows its
// fields opens with them, and YouTube only with the tools too, because its form checks yt-dlp.
func TestServes(t *testing.T) {
	t.Parallel()

	youTube, subsonic := named(t, gofiaccounts.KindYouTube), named(t, gofiaccounts.KindSubsonic)
	none := deps(t, nil)
	none.Accounts = nil
	accts := deps(t, accounts.NewAccounts(t))

	assert.False(t, none.serves(&subsonic))
	assert.True(t, accts.serves(&subsonic))
	assert.False(t, accts.serves(&youTube), "no tools to check yt-dlp with")

	accts.Tools = &youtube.Tools{
		Probe:    func(context.Context) toolchain.Toolchain { return accounts.BoardToolchain() },
		Browsers: func(context.Context) ([]browsers.Found, error) { return nil, nil },
	}
	assert.True(t, accts.serves(&youTube))
}

// TestHandOver covers a call of a kind with no form of its own whose secrets store is closed, for
// which the dialog hands over with nothing held and a blank status line, and opens again empty for
// an add.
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

	msg, ok := handover().(secretsMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, secrets.ErrLocked)
	assert.Nil(t, msg.held)
	assert.Empty(t, msg.Key)
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	again := reopened(deps(t, subsonicOver(t, fake)), &msg, nil)
	assert.Equal(t, modeAdd, again.mode)
	assert.True(t, again.inputs.Input(signin.FieldPassword).Empty(), "no secret comes back")
}

// TestDrawOverWithoutForm covers a dialog with no form of its own and one whose code shows alone,
// neither of which draws anything over itself.
func TestDrawOverWithoutForm(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	before := cv.Plain()

	d := New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindSubsonic))
	d.DrawOver(cv, &area, &area, pal)
	assert.Equal(t, before, cv.Plain())

	adder := newFakeYouTube(t)
	adder.Hold = true

	code := ytAdd(t, adder, accounts.Ways{Cookies: true, Google: true})
	ytClient(t, code)
	ytClick(t, code, profileLabel)

	menu := canvas.New(area.Width, area.Height, pal.Base)
	code.DrawOver(menu, &area, &area, pal)
	require.NotEqual(t, before, menu.Plain(), "the profile picker's menu is open")

	_, _ = land(t, code, ytSubmit(code))
	require.True(t, code.alone())

	code.DrawOver(cv, &area, &area, pal)
	assert.Equal(t, before, cv.Plain(), "an open menu hides while the code shows")
}

// TestYouTubeEditAlone covers an edit's Google code, which shows alone in the edit's dialog. The
// dialog is titled Edit and the source's name. It shows Copy link and Cancel, and no Name field or
// Save.
func TestYouTubeEditAlone(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	adder.Hold = true

	d := ytEdit(t, ytDeps(t, adder, boardCookiesLogin()))
	ytClient(t, d)

	_, _ = land(t, d, ytSubmit(d))
	require.True(t, d.alone())

	assert.Equal(t, 0, d.offset(), "the name hides while the code shows")
	assert.Equal(t, -1, d.control(nameControl))
	assert.Nil(t, d.field())
	assert.Equal(t, []string{copyControl, copyCodeControl, cancelControl}, d.buttons())

	frame := drawn(t, d).Plain()
	assert.Contains(t, frame, "╭─ Edit YouTube")
	assert.Contains(t, frame, "Go to www.google.com/device and enter:")
	assert.Contains(t, frame, googletest.UserCode)
	assert.NotContains(t, frame, form.NameCopy)
}

// TestYouTubeGoogleFails covers the failures of a Google account's add.
//
// Each goes back to the form with its fields kept and the focus on Add source. One is a client
// Google refuses at the start. The others come during the wait, which are a sign-in the user
// denied, an API the project has not enabled, and a project over its quota.
func TestYouTubeGoogleFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		start error
		wait  error
		name  string
		want  string
	}{
		{
			name: "client", start: fmt.Errorf("start the Google sign-in: %w", signin.ErrInvalidClient),
			want: "Wrong client, or not the TVs and Limited Input type",
		},
		{name: "denied", wait: signin.ErrDenied, want: "The Google account denied access"},
		{
			name: "api", wait: fmt.Errorf("read the channel: %w", signin.ErrAPIDisabled),
			want: "Enable the YouTube Data API v3 in the Cloud project",
		},
		{name: "quota", wait: signin.ErrQuota, want: "The Cloud project used up its YouTube quota for today"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr, adder.Err = tt.start, tt.wait

			d := ytAdd(t, adder, accounts.Ways{Google: true})
			ytClient(t, d)

			wait, _ := land(t, d, ytSubmit(d))
			if tt.wait != nil {
				batch, ok := wait().(tea.BatchMsg)
				require.True(t, ok)

				_, closed := land(t, d, batch[0])
				require.False(t, closed)
			}

			assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, d.status)
			assert.True(t, d.ownShows())
			assert.Equal(t, ytControl(t, d, addLabel), designtest.Focused(t, d))

			adder.StartErr, adder.Err = nil, nil

			assert.NotNil(t, ytSubmit(d), "the fields stay for another try")
			assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
		})
	}
}

// TestYouTubeCountdown covers the code's countdown, which each tick moves on while the code is
// valid, up to its last second. Once it runs out, the wait stops, the form says so with the focus
// on Add source, and a later tick does nothing.
//
// The bubble's clock stands still while the code is asked for. The code is then valid for exactly
// as long as Google says.
func TestYouTubeCountdown(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	adder.Hold = true

	synctest.Test(t, func(t *testing.T) {
		now := time.Now()

		clocked := ytDeps(t, adder, youtubelogin.Login{})
		clocked.Now = func() time.Time { return now }

		d := ytChecked(t, New(clocked, named(t, gofiaccounts.KindYouTube)), accounts.Ways{Google: true})
		ytClient(t, d)

		_, _ = land(t, d, ytSubmit(d))
		require.True(t, d.alone())

		tick := code.TickMsg{Owner: d, Gen: d.gen}

		next, _, ok := d.Land(tick)
		require.True(t, ok)
		assert.NotNil(t, next, "the countdown moves on")

		now = now.Add(accounts.GoogleCodeLife - time.Second)

		next, _, ok = d.Land(tick)
		require.True(t, ok)
		assert.NotNil(t, next, "the code is valid for its last second")
		assert.True(t, d.pending.Waiting(), "the wait goes on")

		now = now.Add(time.Second)

		next, _, ok = d.Land(tick)
		require.True(t, ok)
		assert.Nil(t, next)
		assert.Equal(t, form.Status{Text: status.CodeExpiredCopy, Tone: form.ToneFailed}, d.status)
		assert.True(t, d.ownShows())
		assert.Equal(t, ytControl(t, d, addLabel), designtest.Focused(t, d))
		assert.False(t, d.pending.Waiting(), "the wait stopped")

		next, _, ok = d.Land(tick)
		require.True(t, ok)
		assert.Nil(t, next, "a tick after the wait does nothing")

		d.Release()
	})
}

// TestYouTubeGoogleNoKeyring covers a Google account's add while no secrets store answers, or the
// secrets file is locked.
//
// The dialog hands over to the flow that opens the store, with what was in its form. That flow
// opens the dialog again on the Google account. An edit that turns the Google account on opens its
// Edit dialog again with the row checked, and one that turns it off opens its Edit dialog again as
// the source is.
func TestYouTubeGoogleNoKeyring(t *testing.T) {
	t.Parallel()

	for _, cause := range []error{secrets.ErrUnavailable, secrets.ErrLocked, secrets.ErrNoFile} {
		t.Run(cause.Error(), func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			adder.StartErr = fmt.Errorf("open secrets: %w", cause)

			d := ytAdd(t, adder, accounts.Ways{Google: true})
			ytClient(t, d)

			want := ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true})
			ytType(t, want, signindialog.ClientIDCopy, accounts.BoardClientID)

			msg := handedOver(t, d)
			require.ErrorIs(t, msg.Err, cause)
			assert.Empty(t, msg.Key)
			assert.Equal(t, modeAdd, msg.mode)
			assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
			assert.Equal(t, want.own.Held(), msg.held, "the ask carries the form but its secret")

			dep := ytDeps(t, adder, boardCookiesLogin())

			on := ytEdit(t, dep)
			ytClient(t, on)

			msg = handedOver(t, on)
			assert.Equal(t, accounts.YouTubeKey, msg.Key)
			assert.Equal(t, modeEdit, msg.mode)

			again := reopened(dep, &msg, boardYouTube())
			t.Cleanup(again.Release)
			assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, ytMode(t, again), "the edit opens again on the Google account")

			adder.Err = adder.StartErr
			off := ytEdit(t, ytDeps(t, adder, youtubelogin.Login{Cookies: nil, Channel: "nick", Google: true}))
			ytClick(t, off, googleLabel)

			msg = handedOver(t, off)
			again = reopened(dep, &msg, boardYouTube())
			t.Cleanup(again.Release)
			assert.Equal(t, accounts.Ways{Cookies: true}, ytMode(t, again), "the edit opens again as the source is")
		})
	}
}

// TestYouTubeCodeKeys covers the keys and clicks while the code shows alone. Enter on Copy link
// copies Google's device page with its scheme, and Cancel closes the dialog by key and by click.
// Other keys and a click where the form shows Add source do nothing.
func TestYouTubeCodeKeys(t *testing.T) {
	t.Parallel()

	add := ytControl(t, ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true}), addLabel)
	d := youtubeCodeBoard(t)

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, ask.CopyMsg{Text: "https://www.google.com/device"}, cmd())

	designtest.Keys(t, d, keymap.Space, "a")
	assert.True(t, d.alone())

	copied, closed := d.Click(d.control(copyControl))
	assert.False(t, closed)
	assert.NotNil(t, copied)

	cmd, closed = d.Click(add)
	assert.Nil(t, cmd)
	assert.False(t, closed)

	_, closed = d.Click(d.control(cancelControl))
	assert.True(t, closed)

	esc := youtubeCodeBoard(t)
	_, closed = esc.Key(keymap.Esc, "")
	assert.True(t, closed)
}

// TestYouTubeStaleOutcomes covers outcomes the dialog stopped waiting for. Those are another
// dialog's check of yt-dlp, an add of an earlier call, and the end of a wait the dialog stopped
// itself.
func TestYouTubeStaleOutcomes(t *testing.T) {
	t.Parallel()

	d := ytAdd(t, newFakeYouTube(t), accounts.Ways{})
	other := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	probed := openOutcomes(t, other)[0]

	_, _, ok := d.Land(probed)
	assert.False(t, ok)
	assert.Contains(t, drawn(t, d).Plain(), "Checking yt-dlp…", "the dialog's own check still runs")

	add := ytSubmit(d)
	require.NotNil(t, add)

	stale := ask.ServerAddedMsg{Err: nil, Owner: d, Gen: d.gen - 1, Albums: ask.NoCount}

	_, closed, ok := d.Land(stale)
	assert.True(t, ok, "the dialog's own outcome")
	assert.False(t, closed, "of a call it no longer waits for")

	canceled := ask.ServerAddedMsg{Err: context.Canceled, Owner: d, Gen: d.gen, Albums: ask.NoCount}

	next, closed, ok := d.Land(canceled)
	assert.True(t, ok)
	assert.False(t, closed)
	assert.Nil(t, next)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status,
		"a wait it stopped says nothing")
}
