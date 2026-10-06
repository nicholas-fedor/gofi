// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
)

var (
	errBusy = errors.New("device busy")
	errLost = errors.New("device lost")
)

func TestCheckAudio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantErr    error
		open       AudioOpener
		name       string
		wantDetail string
	}{
		{
			name: "device works",
			open: func(_ context.Context, opts audio.Options, src audio.FrameSource) (
				audio.Sink, error,
			) {
				return audiotest.NewSink(src, opts.SampleRate, 10), nil
			},
			wantDetail: "48000 Hz, stereo, float32",
		},
		{
			name: "device does not open",
			open: func(context.Context, audio.Options, audio.FrameSource) (audio.Sink, error) {
				return nil, errBusy
			},
			wantErr: errBusy,
		},
		{
			name: "device fails while playing",
			open: func(_ context.Context, opts audio.Options, src audio.FrameSource) (
				audio.Sink, error,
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
}

func TestSilence(t *testing.T) {
	t.Parallel()

	buf := [][2]float64{{1, 1}}
	silence{}.Stream(buf)
	assert.Equal(t, [][2]float64{{0, 0}}, buf)
}
