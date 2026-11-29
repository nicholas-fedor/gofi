// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin/oauth"
)

// failingTransport fails every request, which the HTTP client reports as a [*url.Error] that
// names the request's full URL.
type failingTransport struct{}

// roundTrip sends a request, as an [http.RoundTripper] does.
type roundTrip func(req *http.Request) (*http.Response, error)

// errUnreachable is what failingTransport fails with.
var errUnreachable = errors.New("connection refused")

// RoundTrip fails the request.
func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errUnreachable
}

// RoundTrip sends the request.
func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestRequestFailuresRedacted covers requests that fail on the way: the error names neither the
// query string nor any credential the request carried.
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

// TestBadAnswers covers answers gofi cannot read, which never quote the answer. It also covers
// an access token the API refuses even when new, which needs signing in again. The clock is the
// fake one of a synctest bubble, so the wait for the sign-in's check takes no time.
func TestBadAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := serving(func(resp http.ResponseWriter, req *http.Request) {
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

		client := NewClient(server, "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
		client.config.Endpoint.DeviceAuthURL = "http://fake/device/code"
		client.config.Endpoint.TokenURL, client.api = "http://fake/token", "http://fake"

		_, err := client.startDevice(t.Context())
		require.ErrorIs(t, err, ErrBadResponse)
		assertClean(t, err)

		client.config.Endpoint.DeviceAuthURL = "http://fake/code"

		_, err = client.startDevice(t.Context())
		require.ErrorIs(t, err, ErrBadResponse)

		_, err = client.Session(&oauth.MemoryKeeper{}, refreshOnly()).Channel(t.Context())
		require.ErrorIs(t, err, ErrSignedOut)

		device := &Device{
			Expires: timeFar(), code: secrets.New(googletest.DeviceCode), UserCode: "", URL: DevicePage,
			interval: time.Second,
		}

		_, err = client.waitDevice(t.Context(), device)
		require.ErrorIs(t, err, ErrBadResponse, "a sign-in without a refresh token")
		assertClean(t, err)
	})
}

// TestAddresses covers a client reaching Google itself, and a server at a base URL with Google's
// paths.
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

// assertClean checks that an error holds none of the fake's credentials or codes.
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

// serving returns an HTTP client whose requests handler answers in memory, with no socket, so a
// test in a synctest bubble can send them.
//
// Parameters:
//   - handler: answers the requests.
//
// Returns:
//   - *http.Client: the client.
func serving(handler http.HandlerFunc) *http.Client {
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		answer := httptest.NewRecorder()
		handler(answer, req)

		resp := answer.Result()
		resp.Request = req

		return resp, nil
	})}
}

// timeFar returns a time an hour away, for tokens and codes that do not expire during a test.
//
// Returns:
//   - time.Time: the time.
func timeFar() time.Time {
	return time.Now().Add(time.Hour)
}
