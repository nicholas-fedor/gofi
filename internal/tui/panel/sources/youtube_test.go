// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"fmt"
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestYouTubeCards covers the cards of YouTube sources in each way of reaching the account. A
// card shows:
//   - the host.
//   - the way, as youtubelogin.Of reads it.
//   - a Google account turned off whose client and token the source keeps.
//   - the playlists once counted, for a source with an account.
//   - whether the source is in search.
//
// The credentials show where the settings keep them whenever the source keeps a Google account,
// on or off. They do not show there once the store has lost them. Sign in follows Test only
// while the Google account is on, beside browser cookies too. Edit and Remove end every card.
func TestYouTubeCards(t *testing.T) {
	t.Parallel()

	brave := &browsers.Cookies{Browser: "brave", Profile: ""}

	tests := []struct {
		login   youtubelogin.Login
		err     error
		name    string
		backend string
		details string
		stored  string
		buttons []string
		known   bool
		kept    bool
	}{
		{
			name: "google", known: true, kept: true, login: youtubelogin.Login{Channel: "nick", Google: true},
			details: "youtube.com · Google account · nick · 14 playlists · in search", stored: sourcecard.BackendName(secrets.BackendKeyring),
			buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google without its credentials", known: true, kept: true, login: youtubelogin.Login{Google: true},
			err:     fmt.Errorf("%w: %w", source.ErrSignIn, secrets.ErrNotFound),
			details: "youtube.com · Google account · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "both", known: true, kept: true, login: youtubelogin.Login{Cookies: brave, Channel: "nick", Google: true},
			details: "youtube.com · cookies from Brave · Google account · nick · 14 playlists · in search",
			stored:  sourcecard.BackendName(secrets.BackendKeyring), buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google kept off with cookies", known: true, kept: true, login: youtubelogin.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · Google account off · 14 playlists · in search",
			stored:  sourcecard.BackendName(secrets.BackendKeyring), buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google kept off alone", known: true, kept: true, backend: secrets.BackendFile, login: youtubelogin.Login{},
			details: "youtube.com · Google account off · in search", stored: sourcecard.BackendName(secrets.BackendFile),
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "google forgotten with cookies", known: true, kept: false, login: youtubelogin.Login{Cookies: brave},
			details: "youtube.com · cookies from Brave · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "cookies", known: true,
			login:   youtubelogin.Login{Cookies: &browsers.Cookies{Browser: "chrome", Profile: "Profile 1"}, Google: false},
			details: "youtube.com · cookies from Chrome (Profile 1) · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "no account", known: true, login: youtubelogin.Login{},
			details: "youtube.com · no account · in search", stored: noCredentialsCopy,
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
		{
			name: "not read yet", known: false, details: "youtube.com · 14 playlists · in search", stored: noCredentialsCopy,
			buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup, _, _ := newTestState(t, []sourcecard.Source{{
				Test: nil, Err: tt.err, Key: accountstest.YouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube",
				Host: "youtube.com", Status: source.StatusConnected, InSearch: true, Local: false,
			}})
			lineup.playlists[accountstest.YouTubeKey] = accountstest.YouTubePlaylists
			s.details.backend = secrets.BackendKeyring
			s.details.googles = map[string]bool{accountstest.YouTubeKey: tt.kept}

			if tt.backend != "" {
				s.details.backend = tt.backend
			}

			if tt.known {
				s.details.logins = map[string]youtubelogin.Login{accountstest.YouTubeKey: tt.login}
			}

			shown := s.cards()[0]
			assert.Equal(t, "YouTube", shown.kind)
			assert.Equal(t, tt.details, shown.details)
			assert.Equal(t, tt.stored, shown.stored)
			assert.Equal(t, tt.buttons, shown.buttons)
			src, ok := s.byKey(accountstest.YouTubeKey)
			require.True(t, ok)
			assert.Equal(t, tt.login.Google, s.signsIn(&src), "enter signs in only while Google is on")
		})
	}
}
