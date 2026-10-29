// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestEndpointsTrusts covers the addresses gofi fetches media from itself: https on YouTube's
// media hosts, and plain http from the loopback address only when the source allows it.
func TestEndpointsTrusts(t *testing.T) {
	t.Parallel()

	// tests lists media addresses with whether gofi fetches them, without and with loopback.
	tests := []struct {
		raw      string
		strict   bool
		loopback bool
	}{
		{raw: "https://rr1---sn-fake.googlevideo.com/video", strict: true, loopback: true},
		{raw: "https://www.youtube.com/a", strict: true, loopback: true},
		{raw: "http://rr1.googlevideo.com/video", strict: false, loopback: false},
		{raw: "http://127.0.0.1:4321/media.webm", strict: false, loopback: true},
		{raw: "http://192.168.1.2/media.webm", strict: false, loopback: false},
		{raw: "https://youtube.com.example/a", strict: false, loopback: false},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()

			target, err := url.Parse(tt.raw)
			require.NoError(t, err)
			assert.Equal(t, tt.strict, Endpoints{}.trusts(target), "without loopback")
			assert.Equal(t, tt.loopback, Endpoints{Google: "", LoopbackMedia: true}.trusts(target), "with loopback")
		})
	}
}
