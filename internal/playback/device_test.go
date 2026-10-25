// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// rateFunc reads the sample rate as the function it is.
type rateFunc func(ctx context.Context) (int, error)

// errUnreadable is the failure the unreadable settings return.
var errUnreadable = errors.New("settings unreadable")

// SampleRate calls the function.
//
// Parameters:
//   - ctx: passed to the function.
//
// Returns:
//   - int: the rate.
//   - error: the read failure.
func (f rateFunc) SampleRate(ctx context.Context) (int, error) {
	return f(ctx)
}

// TestOpenDeviceRateFailure covers a sample rate setting that cannot be read, which opens no
// device and builds no controller.
func TestOpenDeviceRateFailure(t *testing.T) {
	t.Parallel()

	asked := false

	settings := rateFunc(func(context.Context) (int, error) {
		asked = true

		return 0, errUnreadable
	})

	ctrl, devices, err := OpenDevice(t.Context(), &DeviceOptions{
		Settings: settings, Sources: nil, Resumer: nil, AppName: "gofi",
		Gain: GainSettings{Mode: 0, Preamp: 0, Fallback: 0, Clip: false}, Null: false,
	})
	require.ErrorIs(t, err, errUnreadable)
	require.Nil(t, ctrl)
	require.Nil(t, devices.FFmpeg)
	require.True(t, asked)
}

// TestOpenOutputNull covers the null output the end-to-end tests play into: it follows the
// tracks' rates in auto, as a sound server's output does, and plays at the rate a setting fixes.
func TestOpenOutputNull(t *testing.T) {
	t.Parallel()

	// tests lists output rates with whether the engine follows the tracks' rates and the rate the
	// output opens at.
	tests := []struct {
		name    string
		rate    int
		follows bool
		want    int
	}{
		{name: "auto", rate: 0, follows: true, want: output.DefaultSampleRate},
		{name: "fixed", rate: 96000, follows: false, want: 96000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			engine, sink, err := openOutput(t.Context(), "gofi", tt.rate, nullOutputs())
			require.NoError(t, err)

			assert.IsType(t, &output.Null{}, sink)
			assert.Equal(t, tt.follows, engine.Follows())
			assert.Equal(t, tt.want, sink.SampleRate())
		})
	}
}
