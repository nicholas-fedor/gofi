// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// TestGetRange covers a range request. The format's headers and the Range header go with it, and
// a partial answer passes. A refusal is a StatusError, which 403 and 410 mark as expired.
func TestGetRange(t *testing.T) {
	t.Parallel()

	server := youtubetest.NewMedia(t, []byte("0123456789"))
	server.Refuse("old", http.StatusForbidden)
	server.Refuse("gone", http.StatusGone)
	server.Refuse("busy", http.StatusTooManyRequests)

	src := newTestSource(t, ytdlptest.New(t), server)
	file := &resolve.Audio{URL: "https://rr1---sn-fake.googlevideo.com/videoplayback?sig=ok", Header: http.Header{}}

	resp, err := src.getRange(t.Context(), file, 2, 4)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, "234", string(body))

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=2-4"}, ranges)

	for sig, isExpired := range map[string]bool{"old": true, "gone": true, "busy": false} {
		file.URL = "https://rr1---sn-fake.googlevideo.com/videoplayback?sig=" + sig

		_, err = src.getRange(t.Context(), file, 0, 4) //nolint:bodyclose // A refusal has no body to close.
		require.ErrorIs(t, err, ErrRefused)
		assert.Equal(t, isExpired, expired(err), sig)
		assert.NotContains(t, err.Error(), "sig=")
	}
}
