// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// approveGoogle runs a Google sign-in a press started to its end: it hands the dialog the code,
// then the outcome of the wait, which the fake approves at once.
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

	wait, closed := ytLanded(t, d, start)
	require.False(t, closed)
	require.Equal(t, phaseWaiting, d.phase)
	require.True(t, d.showsCode())

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = ytLanded(t, d, batch[0])

	return closed
}

// TestYouTubeAddWithoutAccount covers Add source with neither row checked: the add runs as an
// anonymous viewer, the status line says so while it does, a second press waits for it, and the
// add closes the dialog.
func TestYouTubeAddWithoutAccount(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := New(deps(t, adder), youtube.ModeNone)
	d.focus = addControl

	add, closed := d.press()
	require.False(t, closed)
	require.NotNil(t, add)
	assert.Equal(t, form.Status{Text: status.AddingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, d.add(), "one add at a time")

	_, closed = ytLanded(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, "anonymous", adder.Called())
}

// TestYouTubeAddCookies covers Add source with the Browser cookies row alone: the browser and
// the profile the pickers chose go to the add, a profile yt-dlp cannot read is refused in the
// status line without a call, and a failed add shows why on the form.
func TestYouTubeAddCookies(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := New(deps(t, adder), youtube.ModeCookies)

	d.browsers[d.browser].profiles = []string{"-work", "work"}
	d.profile = 1
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	d.profile = 2
	adder.Err = ytdlp.ErrNoYtdlp

	_, closed := ytLanded(t, d, d.add())
	assert.False(t, closed)
	assert.Equal(t, phaseChoosing, d.phase)
	assert.Equal(t, form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "cookies firefox:work", adder.Called())
}

// TestYouTubeAddGoogle covers Add source with the Google account row alone: an empty field is
// refused in the status line, the start shows Google's code with its countdown and starts the
// wait, and the approved add, with no cookies, closes the dialog.
func TestYouTubeAddGoogle(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := New(deps(t, adder), youtube.ModeGoogle)

	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

	d.clientID = form.NewInput(designtest.BoardClientID)
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "Enter the client secret", Tone: form.ToneFailed}, d.status)

	d.clientSecret.Insert(designtest.BoardClientSecret)

	start := d.add()
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)

	wait, closed := ytLanded(t, d, start)
	require.False(t, closed)
	require.NotNil(t, wait)
	assert.Equal(t, phaseWaiting, d.phase)
	assert.True(t, d.showsCode())
	assert.Equal(t, googletest.UserCode, d.code)
	assert.Equal(t, copyControl, d.focus)
	assert.WithinDuration(t, designtest.Now().Add(30*time.Minute), d.expires, time.Minute)

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = ytLanded(t, d, batch[0])
	assert.True(t, closed)
	assert.Equal(t, "start "+designtest.BoardClientID+" "+designtest.BoardClientSecret+"\ngoogle", adder.Called())
}

// TestYouTubeAddBoth covers Add source with both rows checked: a profile yt-dlp cannot read is
// refused before Google is asked for a code, and otherwise the Google sign-in starts and its
// approval adds the source with the browser's cookies beside the Google account.
func TestYouTubeAddBoth(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := New(deps(t, adder), youtube.ModeBoth)
	landOpen(t, d)

	d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)
	d.browsers[d.browser].profiles = []string{"-work"}
	d.profile = 1

	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "probe", adder.Called(), "Google is not asked for a code")

	d.profile = lastUsed

	assert.True(t, approveGoogle(t, d, d.add()))
	assert.Equal(t, "probe\nstart "+designtest.BoardClientID+" "+designtest.BoardClientSecret+"\ngoogle brave", adder.Called())
}

// TestYouTubeEditSave covers Save of an edit through each row: an empty name and a profile yt-dlp
// cannot read are refused without a call, the cookies alone save at once, and with neither row
// checked the source saves with no account.
func TestYouTubeEditSave(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := youtubeEdit(t, adder, boardCookiesLogin())

	d.name = form.NewInput(" ")
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, d.status)

	d.name = form.NewInput("Tubes")
	d.browsers[d.browser].profiles = []string{"-work"}
	d.profile = 1
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "The profile cannot start with - or hold ::", Tone: form.ToneFailed}, d.status)

	d.profile = lastUsed
	_, closed := ytLanded(t, d, d.add())
	assert.True(t, closed)

	d.phase = phaseChoosing
	d.toggle(cookiesControl)
	_, closed = ytLanded(t, d, d.add())
	assert.True(t, closed)

	assert.Equal(t, "probe\nedit "+boardYouTubeKey+" Tubes cookies from Brave\n"+
		"edit "+boardYouTubeKey+" Tubes no account", adder.Called())
}

// TestYouTubeEditGoogleOn covers Save of an edit that turns the Google account on for a source
// without one: Google gives a code for the client typed in, and the approval saves the edit with
// the cookies checked beside it, or with none once the Browser cookies row is unchecked.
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
			d := youtubeEdit(t, adder, boardCookiesLogin())

			d.cookies = tt.cookies
			d.check(googleControl)
			assert.Nil(t, d.add())
			assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

			d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

			assert.True(t, approveGoogle(t, d, d.add()))
			assert.Equal(t, "probe\nstart "+designtest.BoardClientID+" "+designtest.BoardClientSecret+"\n"+
				"edit google "+boardYouTubeKey+" YouTube"+tt.want, adder.Called())
		})
	}
}

// TestYouTubeEditGoogleKept covers Save of an edit of a source with a Google account: with no
// client typed in it saves at once, keeping the Google account beside the cookies now checked,
// unchecking the Google account saves the cookies alone, and a client typed into the checked row
// signs in again with it.
func TestYouTubeEditGoogleKept(t *testing.T) {
	t.Parallel()

	both := youtube.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true}
	adder := newFakeYouTube(t)

	kept := youtubeEdit(t, adder, both)
	assert.Equal(t, youtube.ModeBoth, kept.Mode(), "a source with both shows both rows checked")
	assert.Equal(t, "brave", kept.browserName(), "the browser stays once the browsers are found")

	kept.browser = 1
	_, closed := ytLanded(t, kept, kept.add())
	assert.True(t, closed)

	left := youtubeEdit(t, adder, both)
	left.toggle(googleControl)
	_, closed = ytLanded(t, left, left.add())
	assert.True(t, closed)

	assert.Equal(t, "probe\nclient "+boardYouTubeKey+"\nedit "+boardYouTubeKey+" YouTube cookies from Zen · Google account\n"+
		"probe\nclient "+boardYouTubeKey+"\nedit "+boardYouTubeKey+" YouTube cookies from Brave", adder.Called())

	again := newFakeYouTube(t)
	client := youtubeEdit(t, again, both)
	assert.Equal(t, designtest.BoardClientID, client.clientID.Text(), "the kept client ID shows")

	client.clientID.Wipe()
	client.clientSecret = form.NewInput(designtest.BoardClientSecret)
	assert.Nil(t, client.add())
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, client.status)

	client.clientID = form.NewInput(designtest.BoardClientID)

	assert.True(t, approveGoogle(t, client, client.add()))
	assert.Equal(t, "probe\nclient "+boardYouTubeKey+"\nstart "+designtest.BoardClientID+" "+designtest.BoardClientSecret+"\n"+
		"edit google "+boardYouTubeKey+" YouTube brave", again.Called())
}
