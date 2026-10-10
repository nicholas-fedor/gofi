// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScrub covers cutting every link in a text to its host, signed queries and paths
// included, and dropping control characters.
func TestScrub(t *testing.T) {
	t.Parallel()

	text := "fetch https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET and " +
		"https://manifest.googlevideo.com/api/manifest/hls/sig/SECRET/file.m3u8 failed\x1b[0m\n"

	assert.Equal(t, "fetch https://rr1---sn-x.googlevideo.com and https://manifest.googlevideo.com failed[0m",
		scrub(text))
	assert.Equal(t, "(link)", hostOf("no-host:"))
}

// TestRedact covers cutting the URL of a url.Error to its host, and leaving other errors
// alone.
func TestRedact(t *testing.T) {
	t.Parallel()

	inner := errors.New("connection reset")
	urlErr := &url.Error{Op: "Get", URL: "https://rr1---sn-x.googlevideo.com/videoplayback?sig=SECRET", Err: inner}

	redacted := redact(fmt.Errorf("read: %w", urlErr))
	assert.NotContains(t, redacted.Error(), "SECRET")
	assert.NotContains(t, redacted.Error(), "videoplayback")
	require.ErrorIs(t, redacted, inner)

	plain := errors.New("plain")
	assert.Same(t, plain, redact(plain))
	require.NoError(t, redact(nil))
}
