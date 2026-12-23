// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranged

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// TestGetRange covers a range request. The format's headers and the Range header go with it, and a
// partial answer passes. A refusal is a StatusError, which 403 and 410 mark as expired.
func TestGetRange(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, []byte("0123456789"))
	server.Refuse("old", http.StatusForbidden)
	server.Refuse("gone", http.StatusGone)
	server.Refuse("busy", http.StatusTooManyRequests)

	client := newTestClient(ytdlptest.New(t), server, testIdle)
	file := &resolve.Audio{URL: server.Server().URL + "/videoplayback?sig=ok", Header: http.Header{}}

	resp, err := client.Get(t.Context(), file, 2, 4)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, "234", string(body))

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=2-4"}, ranges)

	for sig, isExpired := range map[string]bool{"old": true, "gone": true, "busy": false} {
		file.URL = server.Server().URL + "/videoplayback?sig=" + sig

		_, err = client.Get(t.Context(), file, 0, 4) //nolint:bodyclose // A refusal has no body to close.
		require.ErrorIs(t, err, ErrRefused)
		assert.Equal(t, isExpired, expired(err), sig)
		assert.NotContains(t, err.Error(), "sig=")
	}
}

// roundTripFunc sends a request.
type roundTripFunc func(req *http.Request) (*http.Response, error)

// RoundTrip sends the request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the function's failure.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestGetEarly covers a URL that YouTube refuses at first. Get asks for it again every half second
// up to the time the URL is available, and once more after it. Another status ends it at once.
func TestGetEarly(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		status    int
		available time.Duration
		served    time.Duration
		wantCode  int
		took      time.Duration
	}{
		"served before its time": {status: 403, available: 5 * time.Second, served: 2 * time.Second, wantCode: 0, took: 2 * time.Second},
		"never served":           {status: 403, available: 2 * time.Second, served: time.Hour, wantCode: 403, took: 2 * time.Second},
		"available already":      {status: 403, available: 0, served: time.Hour, wantCode: 403, took: 0},
		"refused in another way": {status: 429, available: 5 * time.Second, served: time.Hour, wantCode: 429, took: 0},
		"served at once":         {status: 403, available: 5 * time.Second, served: 0, wantCode: 0, took: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				client := earlyClient(tt.status, start.Add(tt.served))
				file := &resolve.Audio{URL: "https://media.invalid/", Header: http.Header{}, Available: start.Add(tt.available)}

				resp, err := client.Get(t.Context(), file, 0, 4)

				assert.Equal(t, tt.took, time.Since(start))

				if tt.wantCode == 0 {
					require.NoError(t, err)
					require.NoError(t, resp.Body.Close())

					return
				}

				status := &StatusError{Code: 0}
				require.ErrorAs(t, err, &status)
				assert.Equal(t, tt.wantCode, status.Code)
			})
		})
	}
}

// TestGetEarlyCanceled covers a caller that stops while Get waits to ask again.
func TestGetEarlyCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		client := earlyClient(http.StatusForbidden, start.Add(time.Hour))
		file := &resolve.Audio{URL: "https://media.invalid/", Header: http.Header{}, Available: start.Add(5 * time.Second)}

		ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
		defer cancel()

		_, err := client.Get(ctx, file, 0, 4) //nolint:bodyclose // A canceled request has no body to close.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 700*time.Millisecond, time.Since(start))
	})
}

// earlyClient returns a client whose media is refused until a time and served from then on.
//
// Parameters:
//   - status: the status of a refusal.
//   - served: when the media is served.
//
// Returns:
//   - *Client: the client.
func earlyClient(status int, served time.Time) *Client {
	return NewClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		code := status
		if !time.Now().Before(served) {
			code = http.StatusPartialContent
		}

		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("01234")), Request: req}, nil
	})}, nil, testIdle)
}
