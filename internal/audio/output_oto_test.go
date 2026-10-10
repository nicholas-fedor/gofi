// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package audio

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestOutputDevice covers the device the audio output reports: its rate and the float32 format
// it opens oto with, and no backend, because oto does not say which one it opened. Device reads
// only the rate, so the test needs no audio device.
func TestOutputDevice(t *testing.T) {
	t.Parallel()

	out := &Output{ctx: nil, player: nil, reader: nil, rate: 48000, mu: sync.Mutex{}}

	assert.Equal(t, Device{Backend: "", Format: "float32", SampleRate: 48000}, out.Device())
}
