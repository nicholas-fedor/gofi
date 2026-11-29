// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// errNoServer is the failure of an output that follows rates where no sound server offers one.
var errNoServer = errors.New("no sound server")

// TestOpenNull covers the null output the end-to-end tests play into. In auto it follows the
// tracks' rates, as a sound server's output does, and ffmpeg decodes at each file's own rate.
// With a fixed rate it plays at that rate, and ffmpeg decodes at that rate too.
func TestOpenNull(t *testing.T) {
	t.Parallel()

	// tests lists output rates with whether the engine follows the tracks' rates, the rate the
	// output opens at and the rate ffmpeg decodes at.
	tests := []struct {
		// name names the case.
		name string
		// rate is the configured rate.
		rate int
		// want is the rate the output opens at.
		want int
		// decode is the rate ffmpeg decodes at.
		decode int
		// follows reports whether the engine follows the tracks' rates.
		follows bool
	}{
		{name: "auto", rate: 0, want: output.DefaultSampleRate, decode: 0, follows: true},
		{name: "fixed", rate: 96000, want: 96000, decode: 96000, follows: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			engine, sink, err := Open(t.Context(), OpenOptions{AppName: "gofi", SampleRate: tt.rate, Output: OutputOf(output.OpenNull)})
			require.NoError(t, err)

			assert.IsType(t, &output.Null{}, sink)
			assert.Equal(t, tt.follows, engine.follow)
			assert.Equal(t, tt.want, sink.SampleRate())
			assert.Equal(t, tt.decode, engine.DecodeRate())
		})
	}
}

// TestOpenFallsBack covers auto where no output follows the rates. The output at one rate opens
// at the default rate, and the engine plays every track at that rate.
func TestOpenFallsBack(t *testing.T) {
	t.Parallel()

	refused := func(context.Context, output.Options, output.FrameSource) (output.DeviceSink, error) {
		return nil, errNoServer
	}
	outs := outputs{following: refused, fixed: OutputOf(output.OpenNull)}

	engine, sink, err := openOutput(t.Context(), "gofi", 0, outs)
	require.NoError(t, err)

	assert.False(t, engine.follow)
	assert.Equal(t, output.DefaultSampleRate, sink.SampleRate())
	assert.Equal(t, output.DefaultSampleRate, engine.DecodeRate())

	_, _, err = openOutput(t.Context(), "gofi", 0, outputs{following: refused, fixed: refused})
	require.ErrorIs(t, err, errNoServer)
}
