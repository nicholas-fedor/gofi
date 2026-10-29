// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"errors"
	"time"
)

// The account's credential fields and its details. The secrets store keeps each credential field
// as one item.
const (
	// FieldClientID holds the app's client ID.
	FieldClientID = "client-id"
	// FieldClientSecret holds the app's client secret.
	FieldClientSecret = "client-secret"
	// FieldRefreshToken holds the account's refresh token, which every renewal replaces.
	FieldRefreshToken = "refresh-token"
	// ExtraRedirect is the detail that records the redirect address the account signed in with,
	// which every grant sends again.
	ExtraRedirect = "redirect"
	// Home is the address the account records, as the card shows it.
	Home = "https://soundcloud.com"
	// Name is the name a source gets when the user names none.
	Name = "SoundCloud"
	// MethodApp signs in with the user's own app: its client ID and client secret under
	// [FieldClientID] and [FieldClientSecret], or the app a source signed in to again keeps.
	MethodApp = "app"
)

// The redirect address gofi signs in through. SoundCloud matches the redirect address a sign-in
// sends against the one registered with the app exactly, port included. Its own sign-in script
// works the same way, with its fixed 127.0.0.1:8765 callback. So gofi always listens on the same
// address.
const (
	// ListenAddress is the loopback address gofi listens on for the browser.
	ListenAddress = "127.0.0.1:8765"
	// CallbackPath is the path of the redirect address.
	CallbackPath = "/callback"
	// RedirectURI is the redirect address to register with the SoundCloud app.
	RedirectURI = "http://" + ListenAddress + CallbackPath
	// WaitTimeout bounds how long a sign-in waits for the browser.
	WaitTimeout = 10 * time.Minute
)

// The failures of a SoundCloud sign-in that the frontends tell apart.
var (
	// ErrCodeRefused is returned when SoundCloud does not take the sign-in's code, such as one
	// that expired or was already used, or a redirect address the app does not have.
	ErrCodeRefused = errors.New(
		"SoundCloud refused the sign-in: sign in again, with the redirect address registered in the app",
	)
	// ErrInvalidClient is returned when SoundCloud does not accept the app: a mistyped client ID or
	// secret, or an app SoundCloud has not approved.
	ErrInvalidClient = errors.New("SoundCloud refused the app: check the client ID and secret")
	// ErrRateLimited is returned for an answer of HTTP 429. SoundCloud sends it when the app has
	// made too many requests or played its 15,000 streams for the day.
	ErrRateLimited = errors.New("SoundCloud is limiting this app's requests or plays for now: try again later")
	// ErrDenied is returned when the user refused the sign-in on SoundCloud.
	ErrDenied = errors.New("the sign-in was refused on SoundCloud")
	// ErrState is returned for a redirect whose state is not the sign-in's, as one another site
	// sent would be.
	ErrState = errors.New("the address is not from this sign-in: its state does not match")
	// ErrNoCode is returned for a redirect without the sign-in's code.
	ErrNoCode = errors.New("the address holds no sign-in code")
	// ErrNotRedirect is returned for an address that is not the sign-in's redirect address.
	ErrNotRedirect = errors.New("the address is not the sign-in's redirect address")
)
