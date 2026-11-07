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
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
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
//   - card: the card.
func (s *State) youtubeCard(src *sourcecard.Source) card {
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

	shown := card{
		status: s.statusOf(src), name: src.Name, kind: src.KindName(),
		details: format.Join(append(parts, src.SearchWord())...), stored: noCredentialsCopy,
		buttons: []string{signin.TestCopy, editButtonCopy, box.RemoveCopy}, focused: false,
	}

	if login.Google {
		shown.buttons = []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, box.RemoveCopy}
	}

	if kept && !errors.Is(src.Err, secrets.ErrNotFound) {
		shown.stored = sourcecard.BackendName(s.details.backend)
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

// readLogins reads how each YouTube account signs in, by key, for the cards. An account whose
// sign-in gofi cannot read is left out, so its card names no way.
//
// Parameters:
//   - all: the accounts.
//
// Returns:
//   - map[string]youtubelogin.Login: the sign-ins, by key.
func readLogins(all []accounts.Account) map[string]youtubelogin.Login {
	logins := map[string]youtubelogin.Login{}

	for i := range all {
		if all[i].Kind != accounts.KindYouTube {
			continue
		}

		login, err := youtubelogin.LoginOf(&all[i])
		if err == nil {
			logins[all[i].Key()] = login
		}
	}

	return logins
}

// keptGoogles reads which YouTube accounts keep a Google sign-in in the secrets store, in use or
// not. It reads them by key, for the cards and the Edit dialog.
//
// Parameters:
//   - all: the accounts.
//
// Returns:
//   - map[string]bool: the keys of the accounts that keep one.
func keptGoogles(all []accounts.Account) map[string]bool {
	kept := map[string]bool{}

	for i := range all {
		if all[i].Kind == accounts.KindYouTube && youtubelogin.KeepsGoogle(&all[i]) {
			kept[all[i].Key()] = true
		}
	}

	return kept
}
