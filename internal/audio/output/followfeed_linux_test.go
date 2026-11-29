// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"math"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

// TestFollowingOutputVolume covers the gain the device ramps to. A change of volume moves a
// little each frame and ends at the new gain. A gain that is not a positive number mutes.
func TestFollowingOutputVolume(t *testing.T) {
	t.Parallel()

	samples := []float32{1, 1, 1, 1, 1, 1, 1, 1}
	end := rampGain(samples, 1, 0.5)
	assert.InDelta(t, 0.5, end, 0)
	assert.InDeltaSlice(t, []float32{0.875, 0.875, 0.75, 0.75, 0.625, 0.625, 0.5, 0.5}, samples, 1e-6)

	synctest.Test(t, func(t *testing.T) {
		device := &fakeDevice{refuse: nil, streams: nil, mu: sync.Mutex{}, released: false}
		out := openFake(t.Context(), t, device, &frameSilence{}, cdRate)

		for _, volume := range []float64{math.NaN(), -1, math.Inf(1)} {
			out.SetVolume(volume)
			assert.Zero(t, math.Float64frombits(out.volume.Load()), "%v", volume)
		}
	})
}
