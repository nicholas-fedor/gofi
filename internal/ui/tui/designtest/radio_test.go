// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestRadioStations covers the Radio board's stations: nine, Groove Salad streaming from the
// board's stream, Radio Paradise's bitrate varying, and the panel they show in.
func TestRadioStations(t *testing.T) {
	t.Parallel()

	all := RadioStations()
	require.Len(t, all, 9)
	assert.Equal(t, RadioStream, all[0].URL)
	assert.True(t, all[1].Variable)
	assert.Equal(t, "NTS Radio 1", all[RadioCursor].Name)

	panel := RadioPanel()
	assert.Len(t, Region(t, RadioBoard, &panel), panel.Height)
}

// TestRadioDecoder covers the decoder the Radio board shows for each codec.
func TestRadioDecoder(t *testing.T) {
	t.Parallel()

	// tests lists each codec and its decoder.
	tests := []struct {
		codec string
		want  ffmpeg.Support
	}{
		{"MP3", ffmpeg.SupportNative},
		{"AAC", ffmpeg.SupportFFmpeg},
		{"HLS/AAC", ffmpeg.SupportNeedsFFmpeg},
		{"", ffmpeg.SupportUnknown},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, RadioDecoder(tt.codec), tt.codec)
	}
}

// TestRadioPlayback covers the Radio board's playback state: Groove Salad streaming as the
// current entry with its title on air.
func TestRadioPlayback(t *testing.T) {
	t.Parallel()

	st := RadioPlayback()
	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, sources.RadioKey, item.Source)
	assert.Equal(t, RadioStream, item.Ref)
	assert.Equal(t, RadioOnAir, st.StreamTitle)
	assert.Equal(t, playback.StatusPlaying, st.Status)
	assert.False(t, RadioEpoch().IsZero())
}
