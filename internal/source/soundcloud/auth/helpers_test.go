// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"net/http"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// roundTrip sends a request.
type roundTrip func(req *http.Request) (*http.Response, error)

// testRedirect is the redirect address the tests sign in with.
const testRedirect = "http://127.0.0.1:8765/callback"

// RoundTrip sends the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the function's failure.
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

// cannedClient returns a client with SoundCloud's addresses that sends its requests through
// client.
//
// Parameters:
//   - client: the HTTP client, such as one that returns the same canned answer to every request.
//
// Returns:
//   - *Client: the client.
func cannedClient(client *http.Client) *Client {
	endpoints := Endpoints{
		Authorize: "https://secure.soundcloud.com/authorize", Token: "https://secure.soundcloud.com/oauth/token",
	}

	return NewClient(client, endpoints, secrets.New("id"), secrets.New("secret"), testRedirect)
}

// answering returns an HTTP client that answers every request with status and body, and no
// Content-Type.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer.
//
// Returns:
//   - *http.Client: the client.
func answering(status int, body string) *http.Client {
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status, Header: http.Header{}, Body: readCloser(body), Request: req,
		}, nil
	})}
}
