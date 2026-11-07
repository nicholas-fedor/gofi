// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// ytDeps returns the dialogs' dependencies over a manager whose YouTube calls reach adder, with
// the adder's yt-dlp and browsers. login is how the edited source reaches its account. The boards'
// clock counts the countdown.
func ytDeps(t *testing.T, adder *accounts.YouTube, login youtubelogin.Login) Deps {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.YouTube = adder

	dep := deps(t, accts)
	dep.Tools = Tools{Probe: adder.Probe, Browsers: adder.Browsers}
	dep.Logins = func(string) (youtubelogin.Login, bool) { return login, login.Google }
	dep.Now = designtest.Now

	return dep
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno. It starts its sign-ins
// against a fresh fake Google and adds the boards' YouTube source.
func newFakeYouTube(t *testing.T) *accounts.YouTube {
	t.Helper()

	return accounts.NewAccounts(t).YouTube
}

// ytAdd returns the dialog that adds a YouTube source over adder, and its form. The rows mode
// names are checked. The focus is in the Client ID field once the Google account row is checked.
func ytAdd(t *testing.T, adder *accounts.YouTube, mode youtubelogin.Mode) (*Dialog, *youTubeForm) {
	t.Helper()

	d := New(ytDeps(t, adder, youtubelogin.Login{}), YouTube())
	t.Cleanup(d.Release)

	f, ok := d.own.(*youTubeForm)
	require.True(t, ok)

	f.cookies = mode == youtubelogin.ModeCookies || mode == youtubelogin.ModeBoth
	f.google = mode == youtubelogin.ModeGoogle || mode == youtubelogin.ModeBoth

	if f.google {
		f.focus = clientIDControl
	}

	return d, f
}

// ytEdit returns the Edit dialog of the boards' YouTube source over adder, and its form. The
// source reaches its account as login says, and keeps a Google sign-in when login has one. What
// the dialog starts as it opens has landed.
func ytEdit(t *testing.T, adder *accounts.YouTube, login youtubelogin.Login) (*Dialog, *youTubeForm) {
	t.Helper()

	d := NewEdit(ytDeps(t, adder, login), YouTube(), boardYouTube())
	t.Cleanup(d.Release)

	landOpen(t, d)

	f, ok := d.own.(*youTubeForm)
	require.True(t, ok)

	return d, f
}

// boardCookiesLogin returns the sign-in of the Edit YouTube board's source: Brave's cookies
// alone.
func boardCookiesLogin() youtubelogin.Login {
	return youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}
}

// landOpen runs what a dialog starts as it opens and hands it the outcomes, which it must take.
func landOpen(t *testing.T, d *Dialog) {
	t.Helper()

	cmd := d.Open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			if each != nil {
				msgs = append(msgs, each())
			}
		}
	}

	for _, msg := range msgs {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}

// youtubeFormBoard returns the Add YouTube dialog its board shows. yt-dlp is checked, and the
// Google account row is checked with the client ID and secret typed in. The Browser cookies row is
// unchecked, and the focus is on the secret.
func youtubeFormBoard(t *testing.T) (*Dialog, *youTubeForm) {
	t.Helper()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeGoogle)
	landOpen(t, d)

	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewMaskedInput()
	f.clientSecret.Insert(accounts.BoardClientSecret)
	f.focus = secretControl

	return d, f
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows: the code waiting
// for approval with 29:41 left by the boards' clock, and the focus on Copy link.
func youtubeCodeBoard(t *testing.T) *Dialog {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	d, f := ytAdd(t, adder, youtubelogin.ModeGoogle)
	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

	_, _ = land(t, d, ytSubmit(d))
	require.True(t, d.alone())

	d.expires = designtest.Now().Add(accounts.BoardGoogleLeft)

	return d
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board: the Browser cookies
// row checked with the browsers found, and the browser picker's menu open.
func browserMenuBoard(t *testing.T) (*Dialog, *youTubeForm) {
	t.Helper()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeCookies)
	landOpen(t, d)

	f.focus = browserControl
	designtest.Keys(t, d, keymap.Enter)
	require.True(t, f.menu.open)

	return d, f
}

// ytSubmit asks the dialog's form for its add or save, as Add source does.
func ytSubmit(d *Dialog) tea.Cmd {
	cmd, _ := d.ownPress(formPress{submit: true, closed: false})

	return cmd
}

// TestNewYouTubeForm covers the form as an add opens it. Neither row is checked, and the focus is
// on the Browser cookies row. Firefox is in the picker and the check of yt-dlp runs. The dialog is
// titled Add YouTube with the client secret masked and no code alone.
func TestNewYouTubeForm(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)
	assert.Equal(t, youtubelogin.ModeNone, f.mode())
	assert.Equal(t, cookiesControl, f.focus)
	assert.Equal(t, "firefox", f.browserName(), "Firefox until the browsers on the computer are known")
	assert.Equal(t, form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, f.probe)
	assert.Equal(t, "Add YouTube", d.title)
	assert.False(t, d.alone())
	assert.True(t, d.ownShows())
	assert.True(t, f.clientSecret.Masked())
}

// TestNewYouTubeEdit covers the form as an edit opens it, titled Edit and the source's name. The
// name is first in the focus order and in focus. The source's rows are checked. Its browser and
// profile are picked even when the computer does not have them. It also covers the rows the name
// adds.
func TestNewYouTubeEdit(t *testing.T) {
	t.Parallel()

	login := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "vivaldi", Profile: "Work"}, Google: false}
	d, f := ytEdit(t, newFakeYouTube(t), login)

	assert.Equal(t, "Edit YouTube", d.title)
	assert.Equal(t, nameControl, f.focus)
	assert.Equal(t, nameControl, f.controls()[0])
	assert.Same(t, &f.name, f.field())
	assert.Equal(t, youtubelogin.ModeCookies, f.mode())
	assert.Equal(t, "vivaldi", f.browserName(), "the browser stays once the browsers are found")
	assert.Equal(t, "Work", f.profileName())
	assert.Equal(t, nameRows, f.top())

	designtest.Keys(t, d, keymap.Enter)
	assert.Equal(t, cookiesControl, f.focus, "enter moves on from the name")

	_, brave := ytEdit(t, newFakeYouTube(t), boardCookiesLogin())
	assert.Equal(t, "brave", brave.browserName())
	assert.Equal(t, lastUsedCopy, brave.profileTitle())

	unread := newYouTubeForm(&formHost{status: new(form.Status), src: boardYouTube(), deps: deps(t, nil)})
	assert.Equal(t, youtubelogin.ModeNone, unread.mode(), "an edit with no logins to read reaches no account")
}

// TestYouTubeControls covers the controls that take focus on the form: each row, the fields of a
// checked row alone, then Cancel and Add source, and the field each focus edits.
func TestYouTubeControls(t *testing.T) {
	t.Parallel()

	_, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	tests := []struct {
		want            []int
		cookies, google bool
	}{
		{want: []int{cookiesControl, googleControl, cancelControl, addControl}},
		{
			cookies: true,
			want:    []int{cookiesControl, browserControl, profileControl, googleControl, cancelControl, addControl},
		},
		{
			google: true,
			want:   []int{cookiesControl, googleControl, clientIDControl, secretControl, cancelControl, addControl},
		},
		{
			cookies: true, google: true,
			want: []int{
				cookiesControl, browserControl, profileControl, googleControl,
				clientIDControl, secretControl, cancelControl, addControl,
			},
		},
	}

	for _, tt := range tests {
		f.cookies, f.google = tt.cookies, tt.google
		assert.Equal(t, tt.want, f.controls(), "cookies %t, google %t", tt.cookies, tt.google)
	}

	for control, want := range map[int]*form.Input{
		clientIDControl: &f.clientID, secretControl: &f.clientSecret,
		browserControl: nil, profileControl: nil, addControl: nil,
	} {
		f.focus = control
		assert.Same(t, want, f.field(), "control %d", control)
	}
}

// TestYouTubeToggle covers checking and unchecking the rows. Each row and its fields belong to
// it, and the buttons belong to no row. A toggle clears a refusal in the status line. A check of a
// checked row keeps the refusal.
func TestYouTubeToggle(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeGoogle)
	refused := form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}

	d.status = refused
	f.check(secretControl)
	assert.Equal(t, refused, d.status, "the row was checked already")

	assert.True(t, f.toggle(profileControl))
	assert.Equal(t, youtubelogin.ModeBoth, f.mode())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	assert.True(t, f.toggle(googleControl))
	assert.True(t, f.toggle(browserControl))
	assert.Equal(t, youtubelogin.ModeNone, f.mode())

	assert.False(t, f.toggle(addControl))
	assert.False(t, f.checked(cancelControl))

	f.check(clientIDControl)
	assert.Equal(t, youtubelogin.ModeGoogle, f.mode())
}

// TestYouTubeRelease covers the dialog closing: it wipes the client ID and secret and stops the
// wait for approval.
func TestYouTubeRelease(t *testing.T) {
	t.Parallel()

	d := youtubeCodeBoard(t)
	f, ok := d.own.(*youTubeForm)
	require.True(t, ok)

	d.Release()

	assert.Nil(t, d.cancel, "the wait stopped")
	assert.True(t, f.clientID.Empty())
	assert.True(t, f.clientSecret.Empty())
}
