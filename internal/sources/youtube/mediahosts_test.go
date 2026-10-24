// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package youtube

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTrustedMedia covers the addresses gofi fetches media from itself: https on YouTube's media
// hosts, and no plain http or loopback address.
func TestTrustedMedia(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{
		"https://rr1---sn-fake.googlevideo.com/video": true,
		"https://www.youtube.com/a":                   true,
		"http://rr1.googlevideo.com/video":            false,
		"http://127.0.0.1:4321/media.webm":            false,
		"https://youtube.com.example/a":               false,
	} {
		target, err := url.Parse(raw)
		require.NoError(t, err)
		assert.Equal(t, want, trustedMedia(target), raw)
	}
}
