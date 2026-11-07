// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// approveGoogle runs a Google sign-in a press started to its end. It hands the dialog the code,
// which shows alone. Then it hands over the outcome of the wait, which the fake approves at once.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - start: the start the press returned.
//
// Returns:
//   - bool: whether the approved sign-in closed the dialog.
func approveGoogle(t *testing.T, d *Dialog, start tea.Cmd) bool {
	t.Helper()

	wait, closed := land(t, d, start)
	require.False(t, closed)
	require.True(t, d.alone())

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = land(t, d, batch[0])

	return closed
}

// TestYouTubeAddWithoutAccount covers Add source with neither row checked. The add runs as an
// anonymous viewer, and the status line says so while it does. A second press waits for it. The
// add closes the dialog.
func TestYouTubeAddWithoutAccount(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d, f := ytAdd(t, adder, youtubelogin.ModeNone)
	f.focus = addControl

	add, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, add)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, ytSubmit(d), "one add at a time")

	_, closed = land(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, "anonymous", adder.Called())
}

// TestYouTubeAddCookies covers Add source with the Browser cookies row alone. The browser and
// the profile the pickers chose go to the add. A profile yt-dlp cannot read is refused in the
// status line without a call. A failed add shows why on the form, with the focus on Add source.
func TestYouTubeAddCookies(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d, f := ytAdd(t, adder, youtubelogin.ModeCookies)

	f.browsers[f.browser].Profiles = []string{"-work", "work"}
	f.profile = 1
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	f.profile = 2
	adder.Err = toolchain.ErrNoYtdlp

	_, closed := land(t, d, ytSubmit(d))
	assert.False(t, closed)
	assert.True(t, d.ownShows())
	assert.Equal(t, addControl, f.focus)
	assert.Equal(t, form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "cookies firefox:work", adder.Called())
}

// TestYouTubeAddGoogle covers Add source with the Google account row alone. An empty field is
// refused in the status line. The start shows Google's code alone with its countdown and starts
// the wait. The approved add, with no cookies, closes the dialog.
func TestYouTubeAddGoogle(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d, f := ytAdd(t, adder, youtubelogin.ModeGoogle)

	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

	f.clientID = form.NewInput(accounts.BoardClientID)
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the client secret", Tone: form.ToneFailed}, d.status)

	f.clientSecret.Insert(accounts.BoardClientSecret)

	start := ytSubmit(d)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.True(t, d.ownShows(), "the form shows while Google is asked for a code")

	wait, closed := land(t, d, start)
	require.False(t, closed)
	require.NotNil(t, wait)
	assert.True(t, d.alone())
	assert.Equal(t, googletest.UserCode, d.code)
	assert.Equal(t, d.Control(CopyControl), d.Focus())
	assert.Equal(t, []string{CopyControl, CancelControl}, d.buttons())
	assert.WithinDuration(t, designtest.Now().Add(30*time.Minute), d.expires, time.Minute)

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = land(t, d, batch[0])
	assert.True(t, closed)
	assert.Equal(t, "start "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\ngoogle", adder.Called())
}

// TestYouTubeAddBoth covers Add source with both rows checked. A profile yt-dlp cannot read is
// refused before Google is asked for a code. Otherwise the Google sign-in starts, and its approval
// adds the source with the browser's cookies beside the Google account.
func TestYouTubeAddBoth(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d, f := ytAdd(t, adder, youtubelogin.ModeBoth)
	landOpen(t, d)

	f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)
	f.browsers[f.browser].Profiles = []string{"-work"}
	f.profile = 1

	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "probe", adder.Called(), "Google is not asked for a code")

	f.profile = lastUsed

	assert.True(t, approveGoogle(t, d, ytSubmit(d)))
	assert.Equal(t, "probe\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\ngoogle brave",
		adder.Called())
}

// TestYouTubeEditSave covers Save of an edit through each row. An empty name and a profile yt-dlp
// cannot read are refused without a call. The cookies alone save at once. With neither row
// checked the source saves with no account.
func TestYouTubeEditSave(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d, f := ytEdit(t, adder, boardCookiesLogin())

	f.name = form.NewInput(" ")
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	f.name = form.NewInput("Tubes")
	f.browsers[f.browser].Profiles = []string{"-work"}
	f.profile = 1
	assert.Nil(t, ytSubmit(d))
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	f.profile = lastUsed
	save := ytSubmit(d)
	assert.Equal(t, form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}, d.status)

	_, closed := land(t, d, save)
	assert.True(t, closed)

	f.toggle(cookiesControl)
	_, closed = land(t, d, ytSubmit(d))
	assert.True(t, closed)

	assert.Equal(t, "probe\nedit "+accounts.YouTubeKey+" Tubes cookies from Brave\n"+
		"edit "+accounts.YouTubeKey+" Tubes no account", adder.Called())
}

// TestYouTubeEditGoogleOn covers Save of an edit that turns the Google account on for a source
// without one. Google gives a code for the client typed in, which shows alone. The approval saves
// the edit with the cookies checked beside it, or with none once the Browser cookies row is
// unchecked.
func TestYouTubeEditGoogleOn(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name    string
		want    string
		cookies bool
	}{
		{name: "beside the cookies", cookies: true, want: " brave"},
		{name: "alone", cookies: false, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			adder := newFakeYouTube(t)
			d, f := ytEdit(t, adder, boardCookiesLogin())

			f.cookies = tt.cookies
			f.check(googleControl)
			assert.Nil(t, ytSubmit(d))
			assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

			f.clientID, f.clientSecret = form.NewInput(accounts.BoardClientID), form.NewInput(accounts.BoardClientSecret)

			assert.True(t, approveGoogle(t, d, ytSubmit(d)))
			assert.Equal(t, "probe\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\n"+
				"edit google "+accounts.YouTubeKey+" YouTube"+tt.want, adder.Called())
		})
	}
}

// TestYouTubeEditGoogleKept covers Save of an edit of a source with a Google account. With no
// client typed in, it saves at once and keeps the Google account beside the cookies the edit
// checks. Unchecking the Google account saves the cookies alone. A client typed into the checked
// row signs in again with it.
func TestYouTubeEditGoogleKept(t *testing.T) {
	t.Parallel()

	both := youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)

	kept, keptForm := ytEdit(t, adder, both)
	assert.Equal(t, youtubelogin.ModeBoth, keptForm.mode(), "a source with both shows both rows checked")
	assert.Equal(t, "brave", keptForm.browserName(), "the browser stays once the browsers are found")

	keptForm.browser = 1
	_, closed := land(t, kept, ytSubmit(kept))
	assert.True(t, closed)

	left, leftForm := ytEdit(t, adder, both)
	leftForm.toggle(googleControl)
	_, closed = land(t, left, ytSubmit(left))
	assert.True(t, closed)

	key := accounts.YouTubeKey
	assert.Equal(t, "probe\nclient "+key+"\nedit "+key+" YouTube cookies from Zen · Google account\n"+
		"probe\nclient "+key+"\nedit "+key+" YouTube cookies from Brave", adder.Called())

	again := newFakeYouTube(t)
	client, clientForm := ytEdit(t, again, both)
	assert.Equal(t, accounts.BoardClientID, clientForm.clientID.Text(), "the kept client ID shows")

	clientForm.clientID.Wipe()
	clientForm.clientSecret = form.NewInput(accounts.BoardClientSecret)
	assert.Nil(t, ytSubmit(client))
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, client.status)

	clientForm.clientID = form.NewInput(accounts.BoardClientID)

	assert.True(t, approveGoogle(t, client, ytSubmit(client)))
	assert.Equal(t, "probe\nclient "+key+"\nstart "+accounts.BoardClientID+" "+accounts.BoardClientSecret+"\n"+
		"edit google "+key+" YouTube brave", again.Called())
}
