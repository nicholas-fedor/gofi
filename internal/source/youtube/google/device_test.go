// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google/googletest"
)

// testPoll is how often the tests check a sign-in.
const testPoll = time.Millisecond

// newTestClient returns a client of the fake's OAuth client that reaches the fake alone.
//
// Parameters:
//   - fake: the fake.
//
// Returns:
//   - *Client: the client.
func newTestClient(fake *googletest.Fake) *Client {
	return NewClient(fake.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
}

// TestDeviceFlow covers the device sign-in. The code shows as Google gives it. A pending check
// and a slow down keep waiting. A refusal, an expired code, a refused client and a client of the
// Desktop type each end the wait with their own error. Every request names Google's OAuth host.
func TestDeviceFlow(t *testing.T) {
	t.Parallel()

	// cases lists each answer the fake gives and how the sign-in ends.
	cases := []struct {
		name   string
		opts   googletest.Options
		secret string
		start  error
		wait   error
		checks int
	}{
		{name: "approved after pending", opts: googletest.Options{Pending: 2}, checks: 3},
		{name: "slow down", opts: googletest.Options{SlowDowns: 2}, checks: 3},
		{name: "access denied", opts: googletest.Options{Deny: true}, wait: youtubekind.ErrDenied, checks: 1},
		{name: "expired token", opts: googletest.Options{Expire: true}, wait: youtubekind.ErrCodeExpired, checks: 1},
		{name: "wrong secret", secret: "wrong", wait: youtubekind.ErrInvalidClient, checks: 1},
		{name: "desktop client", opts: googletest.Options{Desktop: true}, start: youtubekind.ErrInvalidClient},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fake := googletest.New(t, &tc.opts)

			client := newTestClient(fake)
			if tc.secret != "" {
				client = NewClient(fake.Client(), "", secrets.New(googletest.ClientID), secrets.New(tc.secret))
			}

			device, err := client.StartDevice(t.Context())
			if tc.start != nil {
				require.ErrorIs(t, err, tc.start)
				assert.Contains(t, err.Error(), "TVs and Limited Input devices")

				return
			}

			require.NoError(t, err)
			assert.Equal(t, googletest.UserCode, device.UserCode)
			assert.Equal(t, googletest.DevicePage, device.URL)
			assert.WithinDuration(t, time.Now().Add(30*time.Minute), device.Expires, time.Minute)
			assert.Equal(t, 5*time.Second, device.interval)

			device.step = testPoll

			token, err := client.Wait(t.Context(), device, testPoll)
			if tc.wait != nil {
				require.ErrorIs(t, err, tc.wait)
			} else {
				require.NoError(t, err)
				assert.Equal(t, googletest.RefreshToken, token.Refresh.Reveal())
				assert.Equal(t, googletest.AccessPrefix+"1", token.Access.Reveal())
				assert.WithinDuration(t, time.Now().Add(time.Hour), token.Expires, time.Minute)
			}

			assert.Len(t, fake.Calls(), tc.checks+1, "the start and each check")

			for _, host := range fake.Hosts() {
				assert.Equal(t, "oauth2.googleapis.com", host)
			}
		})
	}
}

// TestOverlongLifetimes covers answers whose seconds are too long for a Duration. They get the
// defaults, as an answer that gives none does: 5 seconds between checks and 30 minutes for the
// codes, as RFC 8628 has it, and an hour for an access token. None wraps into a negative wait or
// a time in the past.
func TestOverlongLifetimes(t *testing.T) {
	t.Parallel()

	const overlong = `9223372036854775807`

	server := httptest.NewServer(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/token":
			_, _ = resp.Write([]byte(`{"access_token":"` + googletest.AccessPrefix + `x","expires_in":` + overlong + `}`))
		default:
			_, _ = resp.Write([]byte(`{"device_code":"` + googletest.DeviceCode + `","user_code":"ABC",` +
				`"expires_in":` + overlong + `,"interval":` + overlong + `}`))
		}
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.Client(), "", secrets.New(googletest.ClientID), secrets.New(googletest.ClientSecret))
	client.device, client.token = server.URL+"/device/code", server.URL+"/token"

	device, err := client.StartDevice(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, device.interval)
	assert.WithinDuration(t, time.Now().Add(30*time.Minute), device.Expires, time.Minute)

	token, err := client.Refresh(t.Context(), secrets.New(googletest.RefreshToken))
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(time.Hour), token.Expires, time.Minute)
}

// TestDeviceUnknownClient covers a client ID Google does not know, which also reads as a
// refused client.
func TestDeviceUnknownClient(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{})
	client := NewClient(fake.Client(), "", secrets.New("typo"), secrets.New(googletest.ClientSecret))

	_, err := client.StartDevice(t.Context())
	require.ErrorIs(t, err, youtubekind.ErrInvalidClient)
}

// TestWaitEnds covers a wait that ends before the user approves: a code past its expiry, which
// sends no check, and a context that ends.
func TestWaitEnds(t *testing.T) {
	t.Parallel()

	fake := googletest.New(t, &googletest.Options{Pending: 1000})
	client := newTestClient(fake)

	expired := &Device{
		Expires: time.Now().Add(-time.Second), code: secrets.New(googletest.DeviceCode), UserCode: "",
		URL: youtubekind.DevicePage, interval: testPoll, step: testPoll,
	}

	_, err := client.Wait(t.Context(), expired, 0)
	require.ErrorIs(t, err, youtubekind.ErrCodeExpired)
	assert.Empty(t, fake.Calls())

	stop := errors.New("the user closed the dialog")
	ctx, cancel := context.WithCancelCause(t.Context())

	live := *expired
	live.Expires = time.Now().Add(time.Minute)

	time.AfterFunc(20*time.Millisecond, func() { cancel(stop) })

	_, err = client.Wait(ctx, &live, testPoll)
	require.ErrorIs(t, err, stop)
}
