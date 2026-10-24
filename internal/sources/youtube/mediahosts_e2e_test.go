// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package youtube

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTrustedMediaE2E covers the end-to-end build fetching from the fake media server on the
// loopback address, beside YouTube's own hosts, and nowhere else.
func TestTrustedMediaE2E(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{
		"http://127.0.0.1:4321/media.webm":            true,
		"https://rr1---sn-fake.googlevideo.com/video": true,
		"http://192.168.1.2/media.webm":               false,
		"http://rr1.googlevideo.com/video":            false,
	} {
		target, err := url.Parse(raw)
		require.NoError(t, err)
		assert.Equal(t, want, trustedMedia(target), raw)
	}
}
