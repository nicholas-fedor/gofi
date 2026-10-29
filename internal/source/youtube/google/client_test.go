// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
)

// failingTransport fails every request, which the HTTP client reports as a [*url.Error] that
// names the request's full URL.
type failingTransport struct{}

// errUnreachable is what failingTransport fails with.
var errUnreachable = errors.New("connection refused")

// RoundTrip fails the request.
func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errUnreachable
}

// TestRequestFailuresRedacted covers requests that fail on the way: the error names neither the
// query string nor any credential the request carried.
func TestRequestFailuresRedacted(t *testing.T) {
	t.Parallel()

	client := NewClient(&http.Client{Transport: failingTransport{}}, "", secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))
	ctx := t.Context()

	_, err := client.StartDevice(ctx)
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
// an access token the API refuses even when new, which needs signing in again.
func TestBadAnswers(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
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
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	client.device, client.token, client.api = server.URL+"/device/code", server.URL+"/token", server.URL

	_, err := client.StartDevice(t.Context())
	require.ErrorIs(t, err, ErrBadResponse)
	assertClean(t, err)

	client.device = server.URL + "/code"

	_, err = client.StartDevice(t.Context())
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = client.Session(&oauth.MemoryKeeper{}, refreshOnly()).Channel(t.Context())
	require.ErrorIs(t, err, ErrSignedOut)

	device := &Device{
		Expires: timeFar(), code: secrets.New(googletest.DeviceCode), UserCode: "", URL: youtubekind.DevicePage,
		interval: testPoll, step: testPoll,
	}

	_, err = client.Wait(t.Context(), device, 0)
	require.ErrorIs(t, err, ErrBadResponse, "a sign-in without a refresh token")
	assertClean(t, err)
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

// timeFar returns a time an hour away, for tokens and codes that do not expire during a test.
//
// Returns:
//   - time.Time: the time.
func timeFar() time.Time {
	return time.Now().Add(time.Hour)
}
