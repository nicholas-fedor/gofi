// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// TestNewYouTubeDialog covers the dialog as it opens: no account chosen with the focus on its
// choice, Firefox in the picker, the check of yt-dlp running, and with the Google account chosen,
// the focus in the Client ID field.
func TestNewYouTubeDialog(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)
	assert.Equal(t, youtube.ModeNone, d.mode)
	assert.Equal(t, youtubeNoneControl, d.focus)
	assert.Equal(t, "firefox", d.browserName(), "Firefox until the browsers on the computer are known")
	assert.Equal(t, flowStatus{text: checkingYtdlpCopy, tone: toneBusy}, d.probe)
	assert.Equal(t, youtubeTitle, d.title)
	assert.False(t, d.showsCode())
	assert.True(t, d.clientSecret.masked)

	google := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	assert.Equal(t, youtube.ModeGoogle, google.mode)
	assert.Equal(t, youtubeClientIDControl, google.focus)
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
	assert.Equal(t, flowStatus{text: connectingCopy, tone: toneBusy}, d.status)
	assert.Equal(t, []int{youtubeCopyControl, youtubeCodeCancelControl}, d.controls())
	assert.Nil(t, d.field())
}

// TestYouTubeControls covers the controls that take focus on the form: each way's choice, the
// fields of the chosen way alone, then Cancel and Add source, and the field each focus edits.
func TestYouTubeControls(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	tests := []struct {
		want []int
		mode youtube.Mode
	}{
		{
			mode: youtube.ModeNone,
			want: []int{
				youtubeNoneControl, youtubeCookiesControl, youtubeGoogleControl, youtubeCancelControl, youtubeAddControl,
			},
		},
		{
			mode: youtube.ModeCookies,
			want: []int{
				youtubeNoneControl, youtubeCookiesControl, youtubeBrowserControl, youtubeProfileControl,
				youtubeGoogleControl, youtubeCancelControl, youtubeAddControl,
			},
		},
		{
			mode: youtube.ModeGoogle,
			want: []int{
				youtubeNoneControl, youtubeCookiesControl, youtubeGoogleControl, youtubeClientIDControl,
				youtubeSecretControl, youtubeCancelControl, youtubeAddControl,
			},
		},
	}

	for _, tt := range tests {
		d.choose(tt.mode)
		assert.Equal(t, tt.want, d.controls(), "mode %d", tt.mode)
	}

	for control, want := range map[int]*textField{
		youtubeClientIDControl: &d.clientID, youtubeSecretControl: &d.clientSecret,
		youtubeBrowserControl: nil, youtubeProfileControl: nil, youtubeAddControl: nil,
	} {
		d.focus = control
		assert.Same(t, want, d.field(), "control %d", control)
	}
}

// TestYouTubeChooseClearsRefusal covers a refusal in the status line, which choosing another way
// clears, and choosing the same way keeps.
func TestYouTubeChooseClearsRefusal(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	refused := flowStatus{text: missingCopy + clientIDWhat, tone: toneFailed}

	d.status = refused
	d.choose(youtube.ModeGoogle)
	assert.Equal(t, refused, d.status)

	d.choose(youtube.ModeNone)
	assert.Equal(t, flowStatus{text: "", tone: toneNone}, d.status)
}

// TestYouTubeRelease covers the dialog closing: it wipes the client ID and secret and stops the
// wait for approval.
func TestYouTubeRelease(t *testing.T) {
	t.Parallel()

	d := youtubeFormBoard(t)

	ctx, cancel := context.WithCancel(t.Context())
	d.cancel = cancel

	d.release()

	require.Error(t, ctx.Err(), "the wait stopped")
	assert.Nil(t, d.cancel)
	assert.True(t, d.clientID.empty())
	assert.True(t, d.clientSecret.empty())
}
