// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// errSignInDown is the failure of a sign-in in the wording tests.
var errSignInDown = errors.New("down")

// TestSignInFailed covers how the failure of a new source's sign-in reads, for each kind's
// addition:
//   - a server's failure starts with adding it, or with logging in to it for Jellyfin.
//   - an account of several choices says to name one with --server.
//   - a missing yt-dlp says to install it.
//   - a Google sign-in's failure reads as a sign-in to Google, apart from one the user did not
//     approve in time or the terminal cannot take, which reads as it is.
func TestSignInFailed(t *testing.T) {
	t.Parallel()

	several := fmt.Errorf("pick: %w", signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices))

	tests := []struct {
		// err is the failure.
		err error
		// name names the case.
		name string
		// kind is the source's kind.
		kind string
		// method is the sign-in method.
		method string
		// want is the failure's text, or "" for one that reads as it is.
		want string
	}{
		{
			name: "subsonic", kind: accounts.KindSubsonic, method: signin.MethodPassword, err: errSignInDown,
			want: "add home: down",
		},
		{
			name: "jellyfin", kind: accounts.KindJellyfin, method: signin.MethodQuickConnect, err: errSignInDown,
			want: "log in to home: down",
		},
		{name: "plex", kind: accounts.KindPlex, method: signin.MethodLink, err: errSignInDown, want: "add home: down"},
		{
			name: "several servers", kind: accounts.KindPlex, method: signin.MethodLink, err: several,
			want: "add home: " + several.Error() + " (name one with --server)",
		},
		{
			name: "no yt-dlp", kind: accounts.KindYouTube, method: signin.MethodGoogle, err: toolchain.ErrNoYtdlp,
			want: "add home: yt-dlp is not installed (install yt-dlp, then try again)",
		},
		{
			name: "cookies", kind: accounts.KindYouTube, method: signin.MethodCookies, err: errSignInDown,
			want: "add home: down",
		},
		{
			name: "google", kind: accounts.KindYouTube, method: signin.MethodGoogle, err: errSignInDown,
			want: "sign in to Google: down",
		},
		{
			name: "not approved", kind: accounts.KindYouTube, method: signin.MethodGoogle, err: steps.ErrNotApproved,
			want: "",
		},
		{
			name: "needs the user", kind: accounts.KindYouTube, method: signin.MethodGoogle, err: signin.ErrNeedsUser,
			want: "",
		},
		{
			name: "soundcloud", kind: accounts.KindSoundCloud, method: signin.MethodApp, err: steps.ErrNotApproved,
			want: "add home: " + steps.ErrNotApproved.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := signInFailed(additionOf(tt.kind), "home", tt.method, tt.err)
			require.ErrorIs(t, err, tt.err)

			if tt.want == "" {
				assert.Equal(t, tt.err, err, "the failure reads as it is")

				return
			}

			require.EqualError(t, err, tt.want)
		})
	}
}

// TestAgainFailed covers how the failure of a sign-in again reads for each kind's addition. It
// reads as it is for a Subsonic or Plex server, and as what signs in again for the others.
func TestAgainFailed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// kind is the source's kind.
		kind string
		// want is the failure's text.
		want string
	}{
		{kind: accounts.KindSubsonic, want: "down"},
		{kind: accounts.KindJellyfin, want: "log in: down"},
		{kind: accounts.KindPlex, want: "down"},
		{kind: accounts.KindYouTube, want: "sign in to Google: down"},
		{kind: accounts.KindSoundCloud, want: "sign in to SoundCloud: down"},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			t.Parallel()

			err := againFailed(additionOf(tt.kind), errSignInDown)
			require.ErrorIs(t, err, errSignInDown)
			require.EqualError(t, err, tt.want)
		})
	}
}
