// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// The boards' YouTube source.
const (
	// boardYouTubeKey is the key of the boards' YouTube source.
	boardYouTubeKey = "youtube:5"
	// youtubeDisplay is what the sidebar calls a YouTube source.
	youtubeDisplay = "YouTube"
)

// testSource is a source as the tests' adder hands it back, which the dialog passes on.
type testSource struct {
	// key is the source's key.
	key string
}

// newFakeYouTube returns an adder that finds the boards' yt-dlp with Deno, starts its sign-ins
// against a fresh fake Google, and adds the boards' YouTube source.
func newFakeYouTube(t *testing.T) *designtest.YouTube[testSource] {
	t.Helper()

	return designtest.NewYouTube(t, testSource{key: boardYouTubeKey})
}

// deps returns the dialogs' dependencies over adder, with their calls run at once under the
// test's context and the countdown counted by the boards' clock.
func deps(t *testing.T, adder *designtest.YouTube[testSource]) Deps[testSource] {
	t.Helper()

	return Deps[testSource]{Parent: t.Context(), Adder: adder, Editor: adder, Run: designtest.Run(t), Now: designtest.Now}
}

// boardSource returns the boards' YouTube source, by key and name.
func boardSource() *signin.Source {
	return &signin.Source{Key: boardYouTubeKey, Name: youtubeDisplay, URL: "", User: ""}
}

// boardCookiesLogin returns the sign-in of the Edit YouTube board's source: Brave's cookies
// alone.
func boardCookiesLogin() youtube.Login {
	return youtube.Login{Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false}
}

// landOpen runs what a YouTube dialog starts as it opens, the check of yt-dlp and the search for
// the browsers, and hands the dialog their outcomes, which it must take.
func landOpen(t *testing.T, d *Dialog[testSource]) {
	t.Helper()

	cmd := d.Open()
	require.NotNil(t, cmd)

	msgs := []tea.Msg{cmd()}
	if batch, ok := msgs[0].(tea.BatchMsg); ok {
		msgs = msgs[:0]

		for _, each := range batch {
			msgs = append(msgs, each())
		}
	}

	for _, msg := range msgs {
		_, _, ok := d.Land(msg)
		require.True(t, ok)
	}
}

// youtubeFormBoard returns the Add YouTube dialog its board shows: yt-dlp checked, the Google
// account row checked with the client ID and secret typed in, the Browser cookies row unchecked,
// and the focus on the secret.
func youtubeFormBoard(t *testing.T) *Dialog[testSource] {
	t.Helper()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeGoogle)

	landOpen(t, d)

	d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewMaskedInput()
	d.clientSecret.Insert(designtest.BoardClientSecret)
	d.focus = secretControl

	t.Cleanup(d.Release)

	return d
}

// youtubeCodeBoard returns the Add YouTube dialog its Google code board shows: the code waiting
// for approval with 29:41 left by the boards' clock, and the focus on Copy link.
func youtubeCodeBoard(t *testing.T) *Dialog[testSource] {
	t.Helper()

	adder := newFakeYouTube(t)
	adder.Hold = true

	d := New(deps(t, adder), youtube.ModeGoogle)
	d.clientID, d.clientSecret = form.NewInput(designtest.BoardClientID), form.NewMaskedInput()
	d.clientSecret.Insert(designtest.BoardClientSecret)

	start := d.add()
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Equal(t, phaseWaiting, d.phase)

	d.expires = designtest.Now().Add(designtest.BoardGoogleLeft)

	t.Cleanup(d.Release)

	return d
}

// browserMenuBoard returns the Add YouTube dialog of the browser menu board: the Browser cookies
// row checked with the browsers found, and the browser picker's menu open.
func browserMenuBoard(t *testing.T) *Dialog[testSource] {
	t.Helper()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeCookies)
	landOpen(t, d)

	d.focus = browserControl
	youtubeKeys(t, d, keymap.Enter)
	require.True(t, d.menu.open)

	t.Cleanup(d.Release)

	return d
}

// TestNewYouTubeDialog covers the dialog as it opens: neither row checked with the focus on the
// Browser cookies row, Firefox in the picker, the check of yt-dlp running, with the Google
// account checked, the focus in the Client ID field, and with both, both rows checked.
func TestNewYouTubeDialog(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)
	assert.Equal(t, youtube.ModeNone, d.Mode())
	assert.Equal(t, cookiesControl, d.focus)
	assert.Equal(t, "firefox", d.browserName(), "Firefox until the browsers on the computer are known")
	assert.Equal(t, form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, d.probe)
	assert.Equal(t, title, d.title)
	assert.False(t, d.showsCode())
	assert.True(t, d.clientSecret.Masked())

	google := New(deps(t, newFakeYouTube(t)), youtube.ModeGoogle)
	assert.Equal(t, youtube.ModeGoogle, google.Mode())
	assert.Equal(t, clientIDControl, google.focus)

	both := New(deps(t, newFakeYouTube(t)), youtube.ModeBoth)
	assert.Equal(t, youtube.ModeBoth, both.Mode())
}

// TestNewYouTubeSignIn covers the dialog that signs in to a source again: titled after the
// source, showing the code step from the start with the focus on Copy link, while Google is asked
// for a code.
func TestNewYouTubeSignIn(t *testing.T) {
	t.Parallel()

	src := boardSource()
	d := NewSignIn(deps(t, newFakeYouTube(t)), src)

	assert.Equal(t, "Sign in to YouTube", d.title)
	assert.Equal(t, boardYouTubeKey, d.relink)
	assert.True(t, d.showsCode())
	assert.Equal(t, copyControl, d.focus)
	assert.Equal(t, form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}, d.status)
	assert.Equal(t, []int{copyControl, codeCancelControl}, d.controls())
	assert.Nil(t, d.field())
}

// TestYouTubeControls covers the controls that take focus on the form: each row, the fields of a
// checked row alone, then Cancel and Add source, and the field each focus edits.
func TestYouTubeControls(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeNone)

	tests := []struct {
		want            []int
		cookies, google bool
	}{
		{want: []int{cookiesControl, googleControl, cancelControl, addControl}},
		{
			cookies: true,
			want: []int{
				cookiesControl, browserControl, profileControl, googleControl,
				cancelControl, addControl,
			},
		},
		{
			google: true,
			want: []int{
				cookiesControl, googleControl, clientIDControl, secretControl,
				cancelControl, addControl,
			},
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
		d.cookies, d.google = tt.cookies, tt.google
		assert.Equal(t, tt.want, d.controls(), "cookies %t, google %t", tt.cookies, tt.google)
	}

	for control, want := range map[int]*form.Input{
		clientIDControl: &d.clientID, secretControl: &d.clientSecret,
		browserControl: nil, profileControl: nil, addControl: nil,
	} {
		d.focus = control
		assert.Same(t, want, d.field(), "control %d", control)
	}
}

// TestYouTubeToggle covers checking and unchecking the rows: each row and its fields belong to
// it, a toggle clears a refusal in the status line, a check of a checked row keeps the refusal,
// and the buttons belong to no row.
func TestYouTubeToggle(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFakeYouTube(t)), youtube.ModeGoogle)
	refused := form.Status{Text: status.MissingCopy + signin.ClientIDWhat, Tone: form.ToneFailed}

	d.status = refused
	d.check(secretControl)
	assert.Equal(t, refused, d.status, "the row was checked already")

	assert.True(t, d.toggle(profileControl))
	assert.Equal(t, youtube.ModeBoth, d.Mode())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	assert.True(t, d.toggle(googleControl))
	assert.True(t, d.toggle(browserControl))
	assert.Equal(t, youtube.ModeNone, d.Mode())

	assert.False(t, d.toggle(addControl))
	assert.False(t, d.checked(cancelControl))

	d.check(clientIDControl)
	assert.Equal(t, youtube.ModeGoogle, d.Mode())
}

// TestYouTubeRelease covers the dialog closing: it wipes the client ID and secret and stops the
// wait for approval.
func TestYouTubeRelease(t *testing.T) {
	t.Parallel()

	d := youtubeFormBoard(t)

	ctx, cancel := context.WithCancel(t.Context())
	d.cancel = cancel

	d.Release()

	require.Error(t, ctx.Err(), "the wait stopped")
	assert.Nil(t, d.cancel)
	assert.True(t, d.clientID.Empty())
	assert.True(t, d.clientSecret.Empty())
}
