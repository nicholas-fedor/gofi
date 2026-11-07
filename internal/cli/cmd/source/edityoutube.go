// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// youTubeEditClashes reports whether a YouTube edit both sets and clears a way to reach the
// account, or names --no-account with another way but --forget-google.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - bool: whether its flags clash.
func youTubeEditClashes(change *edit) bool {
	cookies := change.Cookies != ""

	switch {
	case cookies && change.NoCookies, change.Google && (change.NoGoogle || change.ForgetGoogle):
		return true
	case change.NoAccount:
		return cookies || change.NoCookies || change.Google || change.NoGoogle
	default:
		return false
	}
}

// youTubeInputs returns what an edit's flags give a YouTube source. The cookies are the browser
// and profile --cookies-from-browser names, or none for --no-cookies and --no-account. The Google
// account is on for --google, forgotten for --forget-google, or off for --no-google and
// --no-account. A way the flags do not name is left out, so the source keeps it.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *signin.Inputs: the inputs.
//   - error: as [browsers.ParseCookies] returns.
func youTubeInputs(change *edit) (*signin.Inputs, error) {
	cookies, err := editedCookies(change)
	if err != nil {
		return nil, err
	}

	in := &signin.Inputs{Text: map[string]string{}, Secrets: map[string]secrets.Secret{}, SignInAgain: false}
	if cookies != nil || change.NoCookies || change.NoAccount {
		in = youtubelogin.CookiesInputs(cookies)
	}

	switch {
	case change.Google:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOn
	case change.ForgetGoogle:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleForget
	case change.NoGoogle || change.NoAccount:
		in.Text[youtubelogin.FieldGoogle] = youtubelogin.GoogleOff
	default:
	}

	return in, nil
}

// editedCookies reads the browser and profile an edit names.
//
// Parameters:
//   - change: what changes.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil when the edit names none.
//   - error: as [browsers.ParseCookies] returns.
func editedCookies(change *edit) (*browsers.Cookies, error) {
	if change.Cookies == "" {
		return nil, nil //nolint:nilnil // An edit that names no browser is no failure.
	}

	cookies, err := browsers.ParseCookies(change.Cookies)
	if err != nil {
		return nil, err //nolint:wrapcheck // The caller names the source.
	}

	return &cookies, nil
}
