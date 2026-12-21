// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

// tagged is gain data with every value given. The track gain is -7 dB at a peak of 0.5, and the
// album gain is -5 dB at a peak of 0.8.
var tagged = Gain{
	TrackGain: -7, TrackPeak: 0.5, AlbumGain: -5, AlbumPeak: 0.8,
	TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
}

// TestNewGain covers keeping the values a source gives and flagging them. Values that are not
// finite, gains beyond 50 dB, and peaks that are not positive or above 10 count as not given.
func TestNewGain(t *testing.T) {
	t.Parallel()

	assert.Equal(t, tagged, NewGain(new(-7.0), new(0.5), new(-5.0), new(0.8)))
	assert.Equal(t, Gain{}, NewGain(nil, nil, nil, nil))
	assert.Equal(t, Gain{TrackGain: 0, TrackGainKnown: true}, NewGain(new(0.0), nil, nil, nil), "0 dB is a gain")
	assert.Equal(t, Gain{TrackGain: 50, TrackPeak: 10, TrackGainKnown: true, TrackPeakKnown: true},
		NewGain(new(50.0), new(10.0), nil, nil), "the bounds are included")

	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 50.5, -51} {
		assert.Equal(t, Gain{}, NewGain(&bad, nil, &bad, nil), "gain %v", bad)
	}

	for _, bad := range []float64{math.NaN(), math.Inf(1), 0, -0.5, 10.5, 32767} {
		assert.Equal(t, Gain{}, NewGain(nil, &bad, nil, &bad), "peak %v", bad)
	}
}
