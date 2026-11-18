// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// Copy of the YouTube card.
const (
	// playlistWord is what a YouTube card counts.
	playlistWord = "playlist"
	// googleOffCopy names a Google account whose client and token the source keeps but does not
	// use.
	googleOffCopy = "Google account off"
)

// youtubeCard returns the card of a YouTube source. It shows its host and how it reaches the
// account. A source with browser cookies and a Google account names both ways. A Google account
// turned off whose client and token the source keeps is named too. The card shows the playlists
// once a listing has counted them, and whether the source is in search. Only a Google account
// keeps credentials, whether it is on or off. They live where the settings say. The card of a
// source whose Google account is on, beside cookies or not, offers Sign in after Test. So a
// sign-in Google refuses can be renewed. Browser cookies alone and a Google account turned off
// offer Test without Sign in. A browser's session is signed in to in the browser. A source with
// no account has nothing to sign in to. Edit and Remove end every card.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card.Card: the card.
func (s *State) youtubeCard(src *sourcecard.Source) card.Card {
	login, known := s.details.logins[src.Key]
	kept := s.details.googles[src.Key]
	parts := []string{src.Host}

	if known {
		parts = append(parts, loginParts(login, kept)...)
	}

	total, counted := s.deps.Lineup.Playlists(src.Key)
	if counted && (!known || login.Mode() != youtubelogin.ModeNone) {
		parts = append(parts, format.Plural(total, playlistWord))
	}

	shown := card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(),
		Details: format.Join(append(parts, src.SearchWord())...), Stored: noCredentialsCopy,
		Buttons: []string{caption.TestCopy, editButtonCopy, box.RemoveCopy}, Focused: false,
	}

	if login.Google {
		shown.Buttons = []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}
	}

	if kept && !errors.Is(src.Err, secrets.ErrNotFound) {
		shown.Stored = sourcecard.BackendName(s.details.backend)
	}

	return shown
}

// loginParts returns how a YouTube card names the ways a source reaches the account. It is the
// sign-in's summary. For a Google account turned off whose client and token the source keeps, it
// is the browser cookies, if any, and the Google account off.
//
// Parameters:
//   - login: the sign-in.
//   - kept: whether the source keeps a Google account's client and token, as
//     [youtubelogin.KeepsGoogle] reports.
//
// Returns:
//   - []string: the parts of the card's details, such as cookies from Brave and Google account
//     off.
func loginParts(login youtubelogin.Login, kept bool) []string {
	switch {
	case login.Google || !kept:
		return []string{login.Summary()}
	case login.Cookies != nil:
		return []string{login.Cookies.Summary(), googleOffCopy}
	default:
		return []string{googleOffCopy}
	}
}

// signsIn reports whether enter on a source's card signs in to it. It does for a server that
// needs signing in again. It does for a YouTube source whose Google account is on and for a
// SoundCloud source, whose cards offer Sign in at all times.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - bool: whether enter signs in.
func (s *State) signsIn(src *sourcecard.Source) bool {
	switch src.Kind {
	case accounts.KindYouTube:
		return s.details.logins[src.Key].Google
	case accounts.KindSoundCloud:
		return true
	default:
		// A server offers Sign in while it needs signing in again.
	}

	return src.Status == source.StatusSignIn
}
