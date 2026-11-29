// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestYouTubeFailures covers the status line of each failure YouTube words in its own copy, and of
// any other as [status.Failed] words it.
//
// The status line of the YouTube form shows each of its own whole.
func TestYouTubeFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("add YouTube: %w", toolchain.ErrNoYtdlp), want: "yt-dlp not found · see gofi doctor"},
		{err: browsers.ErrBadProfile, want: badProfileCopy},
		{err: fmt.Errorf("start the Google sign-in: %w", google.ErrInvalidClient), want: badClientCopy},
		{err: google.ErrDenied, want: googleDeniedCopy},
		{err: signin.ErrCodeExpired, want: status.CodeExpiredCopy},
		{err: signin.ErrAPIDisabled, want: apiDisabledCopy},
		{err: signin.ErrQuota, want: quotaCopy},
		{err: secrets.ErrUnavailable, want: "No secrets store to keep the credentials in"},
		{err: errors.New("dial tcp: no route"), want: "Dial tcp: no route"},
	}

	kind := youTube()

	for _, tt := range tests {
		assert.Equal(t, form.Status{Text: tt.want, Tone: form.ToneFailed}, kind.Failures.Word(tt.err), "%v", tt.err)
	}

	var line form.Status

	own := kind.NewForm(&youtube.Host{Status: &line, Src: nil, Word: kind.Failures.Word, Deps: youtube.Deps{}})
	pal := designtest.Palette(t)
	area := designtest.DialogArea()

	for _, failure := range kind.Failures {
		line = form.Status{Text: failure.Text, Tone: form.ToneFailed}

		cv := canvas.New(area.Width, area.Height, pal.Base)
		own.Draw(cv, &area, kind.Title, pal)
		assert.Contains(t, cv.Plain(), "× "+failure.Text+" ", "the line shows %q whole", failure.Text)
	}
}
