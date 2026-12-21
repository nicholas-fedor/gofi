// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestOutputDevice covers the device the audio output reports. It gives its rate and the float32
// format it opens oto with. It reports no backend, because oto does not say which one it opened.
// Device reads only the rate, which lets the test run without an audio device.
func TestOutputDevice(t *testing.T) {
	t.Parallel()

	out := &Fixed{ctx: nil, player: nil, reader: nil, rate: 48000, mu: sync.Mutex{}}

	assert.Equal(t, Device{Backend: "", Format: "float32", SampleRate: 48000}, out.Device())
}
