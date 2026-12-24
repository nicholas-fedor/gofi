// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// approve runs the browser's part of a sign-in against the fake. It opens the sign-in link and
// reads the redirect the fake sends back, without following it.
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
//   - the link includes the app, the redirect address, the S256 challenge, and the state, and no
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
	require.ErrorIs(t, err, errCodeRefused, "a code trades once")
}

// TestExchangeRefusals covers a code traded with another verifier and an app with another secret,
// the first of which proves another sign-in.
func TestExchangeRefusals(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	app := fakeClient(fake, fake.Client())
	pkce := NewPKCE()

	back := approve(t, fake, app.AuthorizeURL(pkce))
	code := secrets.New(back.Query().Get("code"))

	_, err := app.Exchange(t.Context(), code, secrets.New("another-verifier"))
	require.ErrorIs(t, err, errCodeRefused)

	wrong := NewClient(fake.Client(), Endpoints{Authorize: fake.AuthorizeURL(), Token: fake.TokenURL()},
		secrets.New(soundcloudtest.ClientID), secrets.New("wrong"), testRedirect)

	_, err = wrong.Refresh(t.Context(), secrets.New(fake.Issue()))
	require.ErrorIs(t, err, errInvalidClient)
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

// TestTokenLifetime covers how long a renewed access token lasts, which is the seconds SoundCloud
// gives. A lifetime too long for a Duration becomes an hour, so it does not wrap into the past.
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
//   - an answer whose body fails to read keeps its cause.
//   - a call whose context ends, which keeps the context's cause.
//   - an empty refresh token, which sends no request.
func TestPostFailures(t *testing.T) {
	t.Parallel()

	_, err := cannedClient(answering(http.StatusTooManyRequests, "")).Refresh(t.Context(), secrets.New("r"))
	require.ErrorIs(t, err, ErrRateLimited)

	_, err = cannedClient(answering(http.StatusOK, `{"refresh_token":"sc-refresh-x"}`)).Refresh(t.Context(),
		secrets.New("r"))
	require.ErrorIs(t, err, ErrBadResponse)
	assert.NotContains(t, err.Error(), "sc-refresh-x")

	_, err = cannedClient(answering(http.StatusOK, `{"access_token":"a"}`)).Exchange(t.Context(), secrets.New("c"),
		secrets.New("v"))
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = cannedClient(answering(http.StatusBadRequest, `{"error":"invalid_request"}`)).Refresh(t.Context(),
		secrets.New("r"))

	var signInErr *signInError

	require.ErrorAs(t, err, &signInErr)
	assert.Equal(t, "SoundCloud's sign-in answered HTTP 400: invalid_request", signInErr.Error())

	broken := &http.Client{Transport: httpxtest.RoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("unreachable")
	})}

	_, err = cannedClient(broken).Refresh(t.Context(), secrets.New("r"))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "secret")

	reset := errors.New("connection reset")
	cut := &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(iotest.ErrReader(reset)),
			Request: req,
		}, nil
	})}

	_, err = cannedClient(cut).Refresh(t.Context(), secrets.New("r"))
	require.ErrorIs(t, err, reset)
	require.NotErrorIs(t, err, ErrBadResponse)
	assert.Equal(t, "renew the SoundCloud sign-in: read SoundCloud's answer: connection reset", err.Error())

	stop := errors.New("stopped")
	ending, cancel := context.WithCancelCause(t.Context())
	midBody := &http.Client{Transport: httpxtest.RoundTripFunc(func(req *http.Request) (*http.Response, error) {
		cancel(stop)

		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{},
			Body: io.NopCloser(iotest.ErrReader(errors.New("closed connection"))), Request: req,
		}, nil
	})}

	_, err = cannedClient(midBody).Refresh(ending, secrets.New("r"))
	require.ErrorIs(t, err, stop)
	require.NotErrorIs(t, err, ErrBadResponse)
	assert.Equal(t, "renew the SoundCloud sign-in: reach SoundCloud: stopped", err.Error())

	sent := false
	counting := &http.Client{Transport: httpxtest.RoundTripFunc(func(*http.Request) (*http.Response, error) {
		sent = true

		return nil, errors.New("unreachable")
	})}

	_, err = cannedClient(counting).Refresh(t.Context(), secrets.New(""))
	require.ErrorIs(t, err, ErrSignedOut)
	assert.False(t, sent, "an empty refresh token sends no request")
}

// TestRefreshRotation covers the refresh token a renewal hands back:
//   - the new one, when the answer gives one in place of the token sent.
//   - the one sent, when the answer gives none.
func TestRefreshRotation(t *testing.T) {
	t.Parallel()

	fake := soundcloudtest.New(t, nil)
	issued := fake.Issue()

	token, err := fakeClient(fake, fake.Client()).Refresh(t.Context(), secrets.New(issued))
	require.NoError(t, err)
	assert.NotEqual(t, issued, token.Refresh.Reveal())
	assert.Equal(t, fake.Refresh(), token.Refresh.Reveal())

	token, err = cannedClient(answering(http.StatusOK, `{"access_token":"a","expires_in":3600}`)).
		Refresh(t.Context(), secrets.New("r"))
	require.NoError(t, err)
	assert.Equal(t, "a", token.Access.Reveal())
	assert.Equal(t, "r", token.Refresh.Reveal())
}

// TestChallenge covers the S256 challenge in the sign-in link, with RFC 7636's own example.
func TestChallenge(t *testing.T) {
	t.Parallel()

	pkce := PKCE{Verifier: secrets.New("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"), State: "state"}

	link, err := url.Parse(cannedClient(http.DefaultClient).AuthorizeURL(pkce))
	require.NoError(t, err)
	assert.Equal(t, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", link.Query().Get("code_challenge"))
	assert.Equal(t, "S256", link.Query().Get("code_challenge_method"))
}

// TestNewPKCE covers a fresh proof key, a verifier of 43 unreserved characters within RFC 7636's 43
// to 128, and a state, both new every time.
func TestNewPKCE(t *testing.T) {
	t.Parallel()

	unreserved := regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

	first, second := NewPKCE(), NewPKCE()

	assert.Regexp(t, unreserved, first.Verifier.Reveal())
	assert.Len(t, first.Verifier.Reveal(), 43)
	assert.NotEmpty(t, first.State)
	assert.NotEqual(t, first.Verifier.Reveal(), second.Verifier.Reveal())
	assert.NotEqual(t, first.State, second.State)
	assert.NotContains(t, first.Verifier.String(), first.Verifier.Reveal(), "the verifier prints redacted")
}
