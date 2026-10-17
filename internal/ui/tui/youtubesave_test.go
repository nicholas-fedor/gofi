// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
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
func approveGoogle(t *testing.T, d *youtubeDialog, start tea.Cmd) bool {
	t.Helper()

	wait, closed := ytLanded(t, d, start)
	require.False(t, closed)
	require.Equal(t, youtubeWaiting, d.phase)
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
	d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeNone)
	d.focus = youtubeAddControl

	add, closed := d.press()
	require.False(t, closed)
	require.NotNil(t, add)
	assert.Equal(t, form.Status{Text: addingCopy, Tone: form.ToneBusy}, d.status)
	assert.Nil(t, d.add(), "one add at a time")

	_, closed = ytLanded(t, d, add)
	assert.True(t, closed)
	assert.Equal(t, "anonymous", adder.called())
}

// TestYouTubeAddCookies covers Add source with the Browser cookies row alone: the browser and
// the profile the pickers chose go to the add, a profile yt-dlp cannot read is refused in the
// status line without a call, and a failed add shows why on the form.
func TestYouTubeAddCookies(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeCookies)

	d.browsers[d.browser].profiles = []string{"-work", "work"}
	d.profile = 1
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: badProfileCopy, Tone: form.ToneFailed}, d.status)

	d.profile = 2
	adder.err = ytdlp.ErrNoYtdlp

	_, closed := ytLanded(t, d, d.add())
	assert.False(t, closed)
	assert.Equal(t, youtubeChoosing, d.phase)
	assert.Equal(t, form.Status{Text: "yt-dlp not found · see gofi doctor", Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "cookies firefox:work", adder.called())
}

// TestYouTubeAddGoogle covers Add source with the Google account row alone: an empty field is
// refused in the status line, the start shows Google's code with its countdown and starts the
// wait, and the approved add, with no cookies, closes the dialog.
func TestYouTubeAddGoogle(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeGoogle)

	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

	d.clientID = form.NewInput(boardClientID)
	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: "Enter the client secret", Tone: form.ToneFailed}, d.status)

	d.clientSecret.Insert(boardClientSecret)

	start := d.add()
	assert.Equal(t, form.Status{Text: connectingCopy, Tone: form.ToneBusy}, d.status)

	wait, closed := ytLanded(t, d, start)
	require.False(t, closed)
	require.NotNil(t, wait)
	assert.Equal(t, youtubeWaiting, d.phase)
	assert.True(t, d.showsCode())
	assert.Equal(t, googletest.UserCode, d.link.Code())
	assert.Equal(t, youtubeCopyControl, d.focus)
	assert.WithinDuration(t, designNow().Add(30*time.Minute), d.expires, time.Minute)

	batch, ok := wait().(tea.BatchMsg)
	require.True(t, ok, "the wait and the countdown's tick")

	_, closed = ytLanded(t, d, batch[0])
	assert.True(t, closed)
	assert.Equal(t, "start "+boardClientID+" "+boardClientSecret+"\ngoogle", adder.called())
}

// TestYouTubeAddBoth covers Add source with both rows checked: a profile yt-dlp cannot read is
// refused before Google is asked for a code, and otherwise the Google sign-in starts and its
// approval adds the source with the browser's cookies beside the Google account.
func TestYouTubeAddBoth(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := newYouTubeDialog(t.Context(), adder, testRun(t), designNow, youtube.ModeBoth)
	landOpen(t, d)

	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)
	d.browsers[d.browser].profiles = []string{"-work"}
	d.profile = 1

	assert.Nil(t, d.add())
	assert.Equal(t, form.Status{Text: badProfileCopy, Tone: form.ToneFailed}, d.status)
	assert.Equal(t, "probe", adder.called(), "Google is not asked for a code")

	d.profile = lastUsed

	assert.True(t, approveGoogle(t, d, d.add()))
	assert.Equal(t, "probe\nstart "+boardClientID+" "+boardClientSecret+"\ngoogle brave", adder.called())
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
	assert.Equal(t, form.Status{Text: badProfileCopy, Tone: form.ToneFailed}, d.status)

	d.profile = lastUsed
	_, closed := ytLanded(t, d, d.add())
	assert.True(t, closed)

	d.phase = youtubeChoosing
	d.toggle(youtubeCookiesControl)
	_, closed = ytLanded(t, d, d.add())
	assert.True(t, closed)

	assert.Equal(t, "probe\nedit "+boardYouTubeKey+" Tubes cookies from Brave\n"+
		"edit "+boardYouTubeKey+" Tubes no account", adder.called())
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
			d.check(youtubeGoogleControl)
			assert.Nil(t, d.add())
			assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, d.status)

			d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

			assert.True(t, approveGoogle(t, d, d.add()))
			assert.Equal(t, "probe\nstart "+boardClientID+" "+boardClientSecret+"\n"+
				"edit google "+boardYouTubeKey+" YouTube"+tt.want, adder.called())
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
	assert.Equal(t, youtube.ModeBoth, checks(kept), "a source with both shows both rows checked")
	assert.Equal(t, "brave", kept.browserName(), "the browser stays once the browsers are found")

	kept.browser = 1
	_, closed := ytLanded(t, kept, kept.add())
	assert.True(t, closed)

	left := youtubeEdit(t, adder, both)
	left.toggle(youtubeGoogleControl)
	_, closed = ytLanded(t, left, left.add())
	assert.True(t, closed)

	assert.Equal(t, "probe\nclient "+boardYouTubeKey+"\nedit "+boardYouTubeKey+" YouTube cookies from Zen · Google account\n"+
		"probe\nclient "+boardYouTubeKey+"\nedit "+boardYouTubeKey+" YouTube cookies from Brave", adder.called())

	again := newFakeYouTube(t)
	client := youtubeEdit(t, again, both)
	assert.Equal(t, boardClientID, client.clientID.Text(), "the kept client ID shows")

	client.clientID.Wipe()
	client.clientSecret = form.NewInput(boardClientSecret)
	assert.Nil(t, client.add())
	assert.Equal(t, form.Status{Text: "Enter the client ID", Tone: form.ToneFailed}, client.status)

	client.clientID = form.NewInput(boardClientID)

	assert.True(t, approveGoogle(t, client, client.add()))
	assert.Equal(t, "probe\nclient "+boardYouTubeKey+"\nstart "+boardClientID+" "+boardClientSecret+"\n"+
		"edit google "+boardYouTubeKey+" YouTube brave", again.called())
}
