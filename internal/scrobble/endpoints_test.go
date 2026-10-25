// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
)

// TestDefaultEndpoints names the real services' API roots.
func TestDefaultEndpoints(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Endpoints{ListenBrainz: listenbrainz.DefaultURL, Lastfm: lastfm.DefaultURL}, DefaultEndpoints())
}

// TestEndpointsWith replaces only the roots that are given.
func TestEndpointsWith(t *testing.T) {
	t.Parallel()

	base := Endpoints{ListenBrainz: "lb", Lastfm: "lfm"}

	// tests lists the roots given with the endpoints With returns.
	tests := []struct {
		name         string
		listenBrainz string
		lastfm       string
		want         Endpoints
	}{
		{name: "none", want: base},
		{name: "listenbrainz", listenBrainz: "fake-lb", want: Endpoints{ListenBrainz: "fake-lb", Lastfm: "lfm"}},
		{name: "lastfm", lastfm: "fake-lfm", want: Endpoints{ListenBrainz: "lb", Lastfm: "fake-lfm"}},
		{
			name: "both", listenBrainz: "fake-lb", lastfm: "fake-lfm",
			want: Endpoints{ListenBrainz: "fake-lb", Lastfm: "fake-lfm"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, base.With(tt.listenBrainz, tt.lastfm))
		})
	}
}
