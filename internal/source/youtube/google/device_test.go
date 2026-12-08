// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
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
)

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
// keeps waiting and checks again a second later, as the fake asks. A slow down keeps waiting
// too. It adds 5 seconds to every later wait, as RFC 8628 section 3.5 asks. A refusal, an
// expired code, a refused client and a client of the Desktop type each end the wait with their
// own error. Every request names Google's OAuth host. The clock is the fake one of a synctest
// bubble, where the waits take no time.
func TestDeviceFlow(t *testing.T) {
	t.Parallel()

	// cases lists each answer the fake gives with how the sign-in ends and how long it waits.
	cases := []struct {
		name    string
		opts    googletest.Options
		secret  string
		start   error
		wait    error
		checks  int
		elapsed time.Duration
	}{
		{name: "approved after pending", opts: googletest.Options{Pending: 2}, checks: 3, elapsed: 3 * time.Second},
		{name: "slow down", opts: googletest.Options{SlowDowns: 2}, checks: 3, elapsed: (1 + 6 + 11) * time.Second},
		{name: "access denied", opts: googletest.Options{Deny: true}, wait: errDenied, checks: 1, elapsed: time.Second},
		{
			name: "expired token", opts: googletest.Options{Expire: true}, wait: errCodeExpired, checks: 1,
			elapsed: time.Second,
		},
		{name: "wrong secret", secret: "wrong", wait: errInvalidClient, checks: 1, elapsed: time.Second},
		{name: "desktop client", opts: googletest.Options{Desktop: true}, start: errInvalidClient},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				fake := googletest.New(t, &tc.opts)

				client := newTestClient(fake)
				if tc.secret != "" {
					client = NewClient(fake.Client(), "", secrets.New(googletest.ClientID), secrets.New(tc.secret))
				}

				device, err := client.startDevice(t.Context())
				if tc.start != nil {
					require.ErrorIs(t, err, tc.start)
					assert.Contains(t, err.Error(), "TVs and Limited Input devices")

					return
				}

				require.NoError(t, err)
				assert.Equal(t, googletest.UserCode, device.UserCode)
				assert.Equal(t, googletest.DevicePage, device.URL)
				assert.WithinDuration(t, time.Now().Add(30*time.Minute), device.Expires, time.Minute)
				assert.Equal(t, time.Second, device.interval)

				begun := time.Now()

				token, err := client.waitDevice(t.Context(), device)
				if tc.wait != nil {
					require.ErrorIs(t, err, tc.wait)
				} else {
					require.NoError(t, err)
					assert.Equal(t, googletest.RefreshToken, token.Refresh.Reveal())
					assert.Equal(t, googletest.AccessPrefix+"1", token.Access.Reveal())
					assert.WithinDuration(t, time.Now().Add(time.Hour), token.Expires, time.Minute)
				}

				assert.Equal(t, tc.elapsed, time.Since(begun), "the waits between the checks")
				assert.Len(t, fake.Calls(), tc.checks+1, "the start and each check")

				for _, host := range fake.Hosts() {
					assert.Equal(t, "oauth2.googleapis.com", host)
				}
			})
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
		resp.Header().Set("Content-Type", "application/json")

		switch req.URL.Path {
		case "/token":
			_, _ = resp.Write([]byte(`{"access_token":"` + googletest.AccessPrefix + `x","expires_in":` + overlong + `}`))
		default:
			_, _ = resp.Write([]byte(`{"device_code":"` + googletest.DeviceCode + `","user_code":"ABC",` +
				`"expires_in":` + overlong + `,"interval":` + overlong + `}`))
		}
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.Client(), server.URL, secrets.New(googletest.ClientID),
		secrets.New(googletest.ClientSecret))

	device, err := client.startDevice(t.Context())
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

	_, err := client.startDevice(t.Context())
	require.ErrorIs(t, err, errInvalidClient)
}

// TestWaitEnds covers a wait that ends before the user approves: a code past its expiry, which
// sends no check, and a context that ends. The clock is the fake one of a synctest bubble.
func TestWaitEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := googletest.New(t, &googletest.Options{Pending: 1000})
		client := newTestClient(fake)

		expired := &deviceSignIn{
			Expires: time.Now().Add(-time.Second), code: secrets.New(googletest.DeviceCode), UserCode: "",
			URL: DevicePage, interval: time.Second,
		}

		_, err := client.waitDevice(t.Context(), expired)
		require.ErrorIs(t, err, errCodeExpired)
		assert.Empty(t, fake.Calls())

		stop := errors.New("the user closed the dialog")
		ctx, cancel := context.WithCancelCause(t.Context())

		live := *expired
		live.Expires = time.Now().Add(time.Minute)

		time.AfterFunc(20*time.Millisecond, func() { cancel(stop) })

		_, err = client.waitDevice(ctx, &live)
		require.ErrorIs(t, err, stop)
	})
}
