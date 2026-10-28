// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// roundTrip sends a request, as an [http.RoundTripper] does.
type roundTrip func(req *http.Request) (*http.Response, error)

// testRedirect is the redirect address the tests sign in with.
const testRedirect = "http://127.0.0.1:8765/callback"

// RoundTrip sends the request.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// fakeClient returns a client of the fake's app, with SoundCloud's addresses the fake answers.
//
// Parameters:
//   - fake: the fake SoundCloud.
//   - client: the HTTP client, such as the fake's.
//
// Returns:
//   - *Client: the client.
func fakeClient(fake *soundcloudtest.Fake, client *http.Client) *Client {
	endpoints := Endpoints{Authorize: fake.AuthorizeURL(), Token: fake.TokenURL()}

	return NewClient(client, endpoints, secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret), testRedirect)
}
