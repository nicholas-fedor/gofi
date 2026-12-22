// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// failingTransport fails every request, which the HTTP client reports as a [*url.Error] that
// includes the request's full URL.
type failingTransport struct{}

// errUnreachable is what failingTransport fails with.
var errUnreachable = errors.New("connection refused")

// RoundTrip fails the request.
//
// Returns:
//   - *http.Response: always nil.
//   - error: always the failure.
func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errUnreachable
}

// TestRequestFailuresRedacted covers requests that fail on the way. The error leaves out the
// query string and each credential the request had.
func TestRequestFailuresRedacted(t *testing.T) {
	t.Parallel()

	client := NewClient(&http.Client{Transport: failingTransport{}}, "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	ctx := t.Context()

	_, err := client.startDevice(ctx)
	require.ErrorIs(t, err, errUnreachable)
	assertClean(t, err)

	_, err = client.Refresh(ctx, secrets.New(googletest.RefreshToken))
	require.ErrorIs(t, err, errUnreachable)
	assertClean(t, err)

	session := client.Session(&oauth.MemoryKeeper{}, &oauth.Token{
		Expires: timeFar(), Access: secrets.New(googletest.AccessPrefix + "9"), Refresh: secrets.New(googletest.RefreshToken),
	})

	_, err = session.Items(ctx, googletest.PlaylistID(0), "page-50")
	require.ErrorIs(t, err, errUnreachable)
	assertClean(t, err)
	assert.NotContains(t, err.Error(), "pageToken")
}

// TestBadAnswers covers answers gofi cannot read.
//
// The failure never quotes the answer. It also covers an access token the API refuses even when
// new, which needs signing in again. The clock is the fake one of a synctest bubble, so the wait
// for the sign-in's check takes no time.
func TestBadAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler := http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
			resp.Header().Set("Content-Type", "application/json")

			switch req.URL.Path {
			case "/token":
				_, _ = resp.Write([]byte(`{"access_token":"` + googletest.AccessPrefix + `x","expires_in":3599}`))
			case "/device/code":
				_, _ = resp.Write([]byte(`{"device_code":"` + googletest.DeviceCode + `"`))
			case "/code":
				_, _ = resp.Write([]byte(`{"user_code":"ABC"}`))
			default:
				resp.WriteHeader(http.StatusUnauthorized)
			}
		})

		server := &http.Client{Transport: httpxtest.Transport{Handler: handler}}

		client := NewClient(server, "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
		client.config.Endpoint.DeviceAuthURL = "http://fake/device/code"
		client.config.Endpoint.TokenURL, client.api = "http://fake/token", "http://fake"

		_, err := client.startDevice(t.Context())
		require.ErrorIs(t, err, errBadResponse)
		assertClean(t, err)

		client.config.Endpoint.DeviceAuthURL = "http://fake/code"

		_, err = client.startDevice(t.Context())
		require.ErrorIs(t, err, errBadResponse)

		_, err = client.Session(&oauth.MemoryKeeper{}, refreshOnly()).Channel(t.Context())
		require.ErrorIs(t, err, ErrSignedOut)

		device := &deviceSignIn{
			Expires: timeFar(), code: secrets.New(googletest.DeviceCode), UserCode: "", URL: DevicePage,
			interval: time.Second,
		}

		_, err = client.waitDevice(t.Context(), device)
		require.ErrorIs(t, err, errBadResponse, "a sign-in without a refresh token")
		assertClean(t, err)
	})
}

// TestAddresses covers the addresses of Google itself, and those of a server at a base URL with
// Google's paths.
func TestAddresses(t *testing.T) {
	t.Parallel()

	device, token, api := addresses("")
	assert.Equal(t, deviceURL, device)
	assert.Equal(t, tokenURL, token)
	assert.Equal(t, apiURL, api)

	device, token, api = addresses("http://127.0.0.1:9")
	assert.Equal(t, "http://127.0.0.1:9/device/code", device)
	assert.Equal(t, "http://127.0.0.1:9/token", token)
	assert.Equal(t, "http://127.0.0.1:9/youtube/v3", api)
}

// assertClean checks that an error's text includes none of the fake's credentials or codes.
//
// Parameters:
//   - t: the test.
//   - err: the error.
func assertClean(t *testing.T, err error) {
	t.Helper()

	for _, secret := range []string{
		googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix, googletest.DeviceCode,
	} {
		assert.NotContains(t, err.Error(), secret)
	}

	assert.NotContains(t, err.Error(), "?", "no query string: %v", err)
}

// timeFar returns a time an hour away, for tokens and codes that do not expire during a test.
//
// Returns:
//   - time.Time: the time.
func timeFar() time.Time {
	return time.Now().Add(time.Hour)
}
