// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestNewYouTubeDialog covers the dialog as it opens: neither row checked with the focus on the
// Browser cookies row, Firefox in the picker, the check of yt-dlp running, with the Google
// account checked, the focus in the Client ID field, and with both, both rows checked.
func TestNewYouTubeDialog(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)
	assert.Equal(t, youtube.ModeNone, checks(d))
	assert.Equal(t, youtubeCookiesControl, d.focus)
	assert.Equal(t, "firefox", d.browserName(), "Firefox until the browsers on the computer are known")
	assert.Equal(t, form.Status{Text: checkingYtdlpCopy, Tone: form.ToneBusy}, d.probe)
	assert.Equal(t, youtubeTitle, d.title)
	assert.False(t, d.showsCode())
	assert.True(t, d.clientSecret.Masked())

	google := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	assert.Equal(t, youtube.ModeGoogle, checks(google))
	assert.Equal(t, youtubeClientIDControl, google.focus)

	both := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeBoth)
	assert.Equal(t, youtube.ModeBoth, checks(both))
}

// TestNewYouTubeSignIn covers the dialog that signs in to a source again: titled after the
// source, showing the code step from the start with the focus on Copy link, while Google is asked
// for a code.
func TestNewYouTubeSignIn(t *testing.T) {
	t.Parallel()

	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
	d := newYouTubeSignIn(t.Context(), newFakeYouTube(t), testRun(t), designNow, &src)

	assert.Equal(t, "Sign in to YouTube", d.title)
	assert.Equal(t, boardYouTubeKey, d.relink)
	assert.True(t, d.showsCode())
	assert.Equal(t, youtubeCopyControl, d.focus)
	assert.Equal(t, form.Status{Text: connectingCopy, Tone: form.ToneBusy}, d.status)
	assert.Equal(t, []int{youtubeCopyControl, youtubeCodeCancelControl}, d.controls())
	assert.Nil(t, d.field())
}

// TestYouTubeControls covers the controls that take focus on the form: each row, the fields of a
// checked row alone, then Cancel and Add source, and the field each focus edits.
func TestYouTubeControls(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	tests := []struct {
		want            []int
		cookies, google bool
	}{
		{want: []int{youtubeCookiesControl, youtubeGoogleControl, youtubeCancelControl, youtubeAddControl}},
		{
			cookies: true,
			want: []int{
				youtubeCookiesControl, youtubeBrowserControl, youtubeProfileControl, youtubeGoogleControl,
				youtubeCancelControl, youtubeAddControl,
			},
		},
		{
			google: true,
			want: []int{
				youtubeCookiesControl, youtubeGoogleControl, youtubeClientIDControl, youtubeSecretControl,
				youtubeCancelControl, youtubeAddControl,
			},
		},
		{
			cookies: true, google: true,
			want: []int{
				youtubeCookiesControl, youtubeBrowserControl, youtubeProfileControl, youtubeGoogleControl,
				youtubeClientIDControl, youtubeSecretControl, youtubeCancelControl, youtubeAddControl,
			},
		},
	}

	for _, tt := range tests {
		d.cookies, d.google = tt.cookies, tt.google
		assert.Equal(t, tt.want, d.controls(), "cookies %t, google %t", tt.cookies, tt.google)
	}

	for control, want := range map[int]*form.Input{
		youtubeClientIDControl: &d.clientID, youtubeSecretControl: &d.clientSecret,
		youtubeBrowserControl: nil, youtubeProfileControl: nil, youtubeAddControl: nil,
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

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	refused := form.Status{Text: missingCopy + clientIDWhat, Tone: form.ToneFailed}

	d.status = refused
	d.check(youtubeSecretControl)
	assert.Equal(t, refused, d.status, "the row was checked already")

	assert.True(t, d.toggle(youtubeProfileControl))
	assert.Equal(t, youtube.ModeBoth, checks(d))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)

	assert.True(t, d.toggle(youtubeGoogleControl))
	assert.True(t, d.toggle(youtubeBrowserControl))
	assert.Equal(t, youtube.ModeNone, checks(d))

	assert.False(t, d.toggle(youtubeAddControl))
	assert.False(t, d.checked(youtubeCancelControl))

	d.check(youtubeClientIDControl)
	assert.Equal(t, youtube.ModeGoogle, checks(d))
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
