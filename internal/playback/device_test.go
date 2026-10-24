// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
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
		Gain: GainSettings{Mode: 0, Preamp: 0, Fallback: 0, Clip: false},
	})
	require.ErrorIs(t, err, errUnreadable)
	require.Nil(t, ctrl)
	require.Nil(t, devices.FFmpeg)
	require.True(t, asked)
}
