// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// Device errors the fake audio openers return.
var (
	// errBusy is the error from a device that does not open.
	errBusy = errors.New("device busy")
	// errLost is the error from a device that fails while playing.
	errLost = errors.New("device lost")
)

// followingSink is a working device that plays each track at its own rate, as the output for
// auto does.
type followingSink struct {
	*audiotest.Sink
}

// Follows reports that the output plays each track at its own rate.
//
// Returns:
//   - bool: always true.
func (followingSink) Follows() bool { return true }

// Device names the sound system.
//
// Returns:
//   - output.Device: PipeWire at the sink's rate.
func (f followingSink) Device() output.Device {
	return output.Device{Backend: "PipeWire", Format: "float32", SampleRate: f.SampleRate()}
}

// TestCheckAudioAuto covers the audio check for auto through an output that plays each track at
// its own rate, which the detail names with its sound system.
func TestCheckAudioAuto(t *testing.T) {
	t.Parallel()

	var asked int

	open := func(_ context.Context, opts output.Options, src output.FrameSource) (output.Sink, error) {
		asked = opts.SampleRate

		return followingSink{Sink: audiotest.NewSink(src, output.DefaultSampleRate, 10)}, nil
	}

	check := CheckAudio(t.Context(), open, 0)
	require.NoError(t, check.Err)
	assert.Zero(t, asked, "the opener decides the rate for auto")
	assert.Equal(t, "PipeWire, each track at its own rate, stereo, float32", check.Detail)
}

// TestCheckAudio covers the audio check's result for a working device, one that does not open,
// and one that fails while playing.
func TestCheckAudio(t *testing.T) {
	t.Parallel()

	// tests lists audio openers that simulate each device behavior and the detail or error the
	// check reports for it.
	tests := []struct {
		wantErr    error
		open       AudioOpener
		name       string
		wantDetail string
	}{
		{
			name: "device works",
			open: func(_ context.Context, opts output.Options, src output.FrameSource) (
				output.Sink, error,
			) {
				return audiotest.NewSink(src, opts.SampleRate, 10), nil
			},
			wantDetail: "48000 Hz, stereo, float32",
		},
		{
			name: "device does not open",
			open: func(context.Context, output.Options, output.FrameSource) (output.Sink, error) {
				return nil, errBusy
			},
			wantErr: errBusy,
		},
		{
			name: "device fails while playing",
			open: func(_ context.Context, opts output.Options, src output.FrameSource) (
				output.Sink, error,
			) {
				sink := audiotest.NewSink(src, opts.SampleRate, 10)
				sink.SetErr(errLost)

				return sink, nil
			},
			wantErr: errLost,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			check := CheckAudio(t.Context(), tt.open, 48000)
			assert.Equal(t, "audio output", check.Name)

			if tt.wantErr != nil {
				require.ErrorIs(t, check.Err, tt.wantErr)

				return
			}

			require.NoError(t, check.Err)
			assert.Equal(t, tt.wantDetail, check.Detail)
		})
	}
}

// TestReport covers the aligned report for passing and failing checks, and that any failure
// returns ErrChecksFailed.
func TestReport(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := Report(&buf, []Check{{Name: "audio output", Detail: "44100 Hz"}})
	require.NoError(t, err)
	assert.Equal(t, "ok  audio output  44100 Hz\n", buf.String())

	buf.Reset()

	err = Report(&buf, []Check{
		{Name: "audio output", Detail: "44100 Hz"},
		{Name: "keyring", Err: errBusy},
	})
	require.ErrorIs(t, err, ErrChecksFailed)
	assert.Equal(t, "ok    audio output  44100 Hz\nFAIL  keyring       device busy\n", buf.String())

	buf.Reset()

	err = Report(&buf, []Check{{Name: "desktop", Detail: "notifications by dunst\x1b]52;c;x\a"}})
	require.NoError(t, err)
	assert.Equal(t, "ok  desktop  notifications by dunst ]52;c;x \n", buf.String(), "another program's text is made safe")
}

// TestReportWarn covers a warning showing as warn without failing the report.
func TestReportWarn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := Report(&buf, []Check{{Name: "ffmpeg", Warn: "not installed"}})
	require.NoError(t, err)
	assert.Equal(t, "warn  ffmpeg  not installed\n", buf.String())
}

// TestCheckFFmpeg covers ffmpeg found on the PATH, and a warning when it is missing. It sets the
// environment, so it does not run in parallel.
func TestCheckFFmpeg(t *testing.T) {
	if _, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate); err == nil {
		check := CheckFFmpeg(t.Context())
		require.NoError(t, check.Err)
		assert.NotEmpty(t, check.Detail)
		assert.Empty(t, check.Warn)
	}

	t.Setenv("PATH", t.TempDir())

	check := CheckFFmpeg(t.Context())
	require.NoError(t, check.Err)
	assert.Contains(t, check.Warn, "not installed")
}

// TestSilence covers that the silent frame source writes zeros.
func TestSilence(t *testing.T) {
	t.Parallel()

	buf := [][2]float64{{1, 1}}
	silence{}.Stream(buf)
	assert.Equal(t, [][2]float64{{0, 0}}, buf)
}

// TestFFmpegCheck covers the ffmpeg check naming the ffmpeg found, and no ffmpeg described as
// none.
func TestFFmpegCheck(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/usr/bin/ffmpeg", ffmpegCheck("/usr/bin/ffmpeg").Detail)
	assert.Empty(t, ffmpegDetail(nil))
}
