// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// approve runs the browser's part of a sign-in against the fake: it opens the sign-in link and
// reads the redirect it answers with, without following it.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - link: the sign-in link.
//
// Returns:
//   - *url.URL: the address the browser ends on.
func approve(t *testing.T, fake *soundcloudtest.Fake, link string) *url.URL {
	t.Helper()

	browser := fake.Client()
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, link, http.NoBody)
	require.NoError(t, err)

	resp, err := browser.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusFound, resp.StatusCode)

	location, err := resp.Location()
	require.NoError(t, err)

	return location
}

// TestSignIn covers the whole sign-in against the fake:
//   - the link carries the app, the redirect address, the S256 challenge and the state, and no
//     secret.
//   - the address the browser ends on gives the code.
//   - the code trades once, with the verifier, for an access token and a refresh token.
func TestSignIn(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	app := fakeClient(fake, fake.Client())
	pkce := NewPKCE()

	link := app.AuthorizeURL(pkce)
	assert.True(t, strings.HasPrefix(link, "https://secure.soundcloud.com/authorize?"))
	assert.Contains(t, link, "code_challenge_method=S256")
	assert.Contains(t, link, "redirect_uri="+url.QueryEscape(testRedirect))
	assert.NotContains(t, link, soundcloudtest.ClientSecret)
	assert.NotContains(t, link, pkce.Verifier.Reveal())

	back := approve(t, fake, link)

	redirect, err := url.Parse(testRedirect)
	require.NoError(t, err)

	code, err := Pasted(back.String(), redirect, pkce.State)
	require.NoError(t, err)

	token, err := app.Exchange(t.Context(), code, pkce.Verifier)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(token.Access.Reveal(), soundcloudtest.AccessPrefix))
	assert.Equal(t, fake.Refresh(), token.Refresh.Reveal())

	_, err = app.Exchange(t.Context(), code, pkce.Verifier)
	require.ErrorIs(t, err, soundcloudkind.ErrCodeRefused, "a code trades once")
}

// TestExchangeRefusals covers a code traded with another verifier, which proves another sign-in,
// and an app with another secret.
func TestExchangeRefusals(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	app := fakeClient(fake, fake.Client())
	pkce := NewPKCE()

	back := approve(t, fake, app.AuthorizeURL(pkce))
	code := secrets.New(back.Query().Get("code"))

	_, err := app.Exchange(t.Context(), code, secrets.New("another-verifier"))
	require.ErrorIs(t, err, soundcloudkind.ErrCodeRefused)

	wrong := NewClient(fake.Client(), Endpoints{Authorize: fake.AuthorizeURL(), Token: fake.TokenURL()},
		secrets.New(soundcloudtest.ClientID), secrets.New("wrong"), testRedirect)

	_, err = wrong.Refresh(t.Context(), secrets.New(fake.Issue()))
	require.ErrorIs(t, err, soundcloudkind.ErrInvalidClient)
	assert.NotContains(t, err.Error(), "wrong")
}

// TestRefreshShapes covers a refresh token SoundCloud refuses, in OAuth's error shape and in
// SoundCloud's own, both of which mean signing in again.
func TestRefreshShapes(t *testing.T) {
	t.Parallel()

	for _, shape := range []bool{false, true} {
		fake := soundcloudtest.New(t, &soundcloudtest.Options{Revoked: true, MessageShape: shape})

		_, err := fakeClient(fake, fake.Client()).Refresh(t.Context(), secrets.New(fake.Issue()))
		require.ErrorIs(t, err, ErrSignedOut, "message shape %t", shape)
		assert.NotContains(t, err.Error(), soundcloudtest.RefreshPrefix)
	}
}

// TestTokenLifetime covers how long a renewed access token lasts: the seconds SoundCloud gives,
// or an hour for a lifetime too long for a Duration, rather than one that wraps into the past.
func TestTokenLifetime(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		expiresIn int
		life      time.Duration
	}{
		{expiresIn: 600, life: 10 * time.Minute},
		{expiresIn: math.MaxInt, life: time.Hour},
	} {
		fake := soundcloudtest.New(t, &soundcloudtest.Options{ExpiresIn: tc.expiresIn})

		token, err := fakeClient(fake, fake.Client()).Refresh(t.Context(), secrets.New(fake.Issue()))
		require.NoError(t, err)
		assert.WithinDuration(t, time.Now().Add(tc.life), token.Expires, time.Minute, "expires_in %d", tc.expiresIn)
	}
}

// TestPostFailures covers the token endpoint's answers gofi cannot use:
//   - HTTP 429.
//   - an answer without an access token.
//   - a sign-in without a refresh token.
//   - an endpoint that cannot be reached, whose error leaves out the query.
func TestPostFailures(t *testing.T) {
	t.Parallel()

	answer := func(status int, body string) *http.Client {
		return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: status, Header: http.Header{}, Body: readCloser(body), Request: req,
			}, nil
		})}
	}

	endpoints := Endpoints{Authorize: "https://secure.soundcloud.com/authorize", Token: "https://secure.soundcloud.com/oauth/token"}
	client := func(http *http.Client) *Client {
		return NewClient(http, endpoints, secrets.New("id"), secrets.New("secret"), testRedirect)
	}

	_, err := client(answer(http.StatusTooManyRequests, "")).Refresh(t.Context(), secrets.New("r"))
	require.ErrorIs(t, err, soundcloudkind.ErrRateLimited)

	_, err = client(answer(http.StatusOK, `{"refresh_token":"sc-refresh-x"}`)).Refresh(t.Context(), secrets.New("r"))
	require.ErrorIs(t, err, ErrBadResponse)
	assert.NotContains(t, err.Error(), "sc-refresh-x")

	_, err = client(answer(http.StatusOK, `{"access_token":"a"}`)).Exchange(t.Context(), secrets.New("c"),
		secrets.New("v"))
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = client(answer(http.StatusBadRequest, `{"error":"invalid_request"}`)).Refresh(t.Context(),
		secrets.New("r"))

	var signInErr *SignInError

	require.ErrorAs(t, err, &signInErr)
	assert.Equal(t, "SoundCloud's sign-in answered HTTP 400: invalid_request", signInErr.Error())

	broken := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unreachable")
	})}

	_, err = client(broken).Refresh(t.Context(), secrets.New("r"))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")
}
