// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
)

// The name of a YouTube source and the fields of its edit.
const (
	// Name is what gofi calls a YouTube source named after its kind, and the name a YouTube
	// source added gets.
	Name = "YouTube"
	// FieldBrowser is the browser yt-dlp reads cookies from, or "" for none. An edit or a
	// sign-in again that leaves it out keeps the source's cookies.
	FieldBrowser = "browser"
	// FieldProfile is the browser's profile, or "" for its default one.
	FieldProfile = "profile"
	// FieldGoogle is on to use the Google account a source keeps, or off to keep it unused. An
	// edit that leaves it out keeps the source's choice.
	FieldGoogle = "use-google"
	// GoogleOn turns the Google account on, as [FieldGoogle]'s value.
	GoogleOn = "on"
	// GoogleOff keeps the Google account unused, as [FieldGoogle]'s value.
	GoogleOff = "off"
	// GoogleForget leaves the Google account and deletes its client and refresh token, as
	// [FieldGoogle]'s value.
	GoogleForget = "forget"
)

// GoogleFields returns the credential fields of a Google account, which the secrets store keeps.
//
// Returns:
//   - []string: the client ID, the client secret and the refresh token.
func GoogleFields() []string {
	return []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
}

// CookiesInputs returns the inputs of a sign-in or an edit, with no credentials yet. The inputs
// read cookies from the browser and profile cookies names, or read none.
//
// Parameters:
//   - cookies: the browser and profile, or nil for none.
//
// Returns:
//   - *signin.Inputs: the inputs, whose Secrets take a Google account's client.
func CookiesInputs(cookies *browsers.Cookies) *signin.Inputs {
	text := map[string]string{FieldBrowser: ""}
	if cookies != nil {
		text[FieldBrowser], text[FieldProfile] = cookies.Browser, cookies.Profile
	}

	return &signin.Inputs{Text: text, Secrets: map[string]secrets.Secret{}}
}
