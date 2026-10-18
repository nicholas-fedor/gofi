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
type rateFunc func(ctx context.Context, key string) (int, error)

// errUnreadable is the failure the unreadable settings return.
var errUnreadable = errors.New("settings unreadable")

// Int calls the function.
//
// Parameters:
//   - ctx: passed to the function.
//   - key: passed to the function.
//
// Returns:
//   - int: the rate.
//   - error: the read failure.
func (f rateFunc) Int(ctx context.Context, key string) (int, error) {
	return f(ctx, key)
}

// TestOpenDeviceRateFailure covers a sample rate setting that cannot be read, which opens no
// device and builds no controller.
func TestOpenDeviceRateFailure(t *testing.T) {
	t.Parallel()

	var asked string

	settings := rateFunc(func(_ context.Context, key string) (int, error) {
		asked = key

		return 0, errUnreadable
	})

	ctrl, devices, err := OpenDevice(t.Context(), &DeviceOptions{
		Settings: settings, Sources: nil, Resumer: nil, AppName: "gofi",
		Gain: GainSettings{Mode: 0, Preamp: 0, Fallback: 0, Clip: false},
	})
	require.ErrorIs(t, err, errUnreadable)
	require.Nil(t, ctrl)
	require.Nil(t, devices.FFmpeg)
	require.Equal(t, sampleRateKey, asked)
}
