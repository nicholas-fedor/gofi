// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// boardYouTube returns the YouTube source the Sources board lists, to sign in to again.
func boardYouTube() *signindialog.Source {
	return &signindialog.Source{Key: designtest.YouTubeKey, Name: youtube.Name, URL: "", User: ""}
}

// TestYouTubeSignIn covers signing in to a YouTube source again: titled after the source, the
// line naming Google's device page while Google is asked for a code, then Google's code as Google
// gives it, in a dialog as tall as Link Plex.
func TestYouTubeSignIn(t *testing.T) {
	t.Parallel()

	accts := designtest.NewAccounts(t)
	accts.YouTube.Hold = true

	d := NewSignIn(deps(t, accts), YouTube(), boardYouTube())
	t.Cleanup(d.Release)

	cmd := d.Open()
	require.NotNil(t, cmd, "the code is asked for as the dialog opens")

	frame := drawn(t, d).Plain()
	assert.Contains(t, frame, "╭─ Sign in to YouTube")
	assert.Contains(t, frame, "Go to www.google.com/device and enter:")
	assert.Contains(t, frame, "◐ "+status.ConnectingCopy)
	assert.NotContains(t, frame, "╭───────────────────╮", "no code before Google gives one")

	land(t, d, cmd)

	assert.Contains(t, drawn(t, d).Plain(), "│     "+googletest.UserCode+"     │")
	assert.Equal(t, "again "+designtest.YouTubeKey, accts.YouTube.Called())
	assert.Equal(t, New(deps(t, designtest.NewAccounts(t)), Plex()).Gaps(), d.Gaps(),
		"the code leaves out the rows Link Plex leaves out")
}

// TestYouTubeFailures covers the status line of each failure YouTube words in its own copy, and
// of any other as [status.Failed] words it.
func TestYouTubeFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("add YouTube: %w", ytdlp.ErrNoYtdlp), want: "yt-dlp not found · see gofi doctor"},
		{err: browsers.ErrBadProfile, want: badProfileCopy},
		{err: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient), want: badClientCopy},
		{err: google.ErrDenied, want: googleDeniedCopy},
		{err: google.ErrCodeExpired, want: status.CodeExpiredCopy},
		{err: google.ErrAPIDisabled, want: apiDisabledCopy},
		{err: google.ErrQuota, want: quotaCopy},
		{err: secrets.ErrUnavailable, want: "No secrets store to keep the credentials in"},
		{err: errors.New("dial tcp: no route"), want: "Dial tcp: no route"},
	}

	kind := YouTube()

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, kind.Word(tt.err), "%v", tt.err)
	}
}
