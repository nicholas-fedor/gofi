// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// errTest is a failure the tests hand the fakes.
var errTest = errors.New("test failure")

// TestRadioStations covers the Radio board's nine stations and the panel they show in. Groove
// Salad streams from the board's stream, and Radio Paradise's bitrate varies.
func TestRadioStations(t *testing.T) {
	t.Parallel()

	all := BoardStations()
	require.Len(t, all, 9)
	assert.Equal(t, RadioStream, all[0].URL)
	assert.True(t, all[1].Variable)
	assert.Equal(t, "NTS Radio 1", all[RadioCursor].Name)

	panel := Panel()
	assert.Len(t, designtest.Region(t, RadioBoard, &panel), panel.Height)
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
		assert.Equal(t, tt.want, Decoder(tt.codec), tt.codec)
	}
}

// TestRadioPlayback covers the Radio board's playback state: Groove Salad streaming as the
// current entry with its title on air.
func TestRadioPlayback(t *testing.T) {
	t.Parallel()

	st := Playback()
	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, source.RadioKey, item.Source)
	assert.Equal(t, RadioStream, item.Ref)
	assert.Equal(t, RadioOnAir, st.StreamTitle)
	assert.Equal(t, playback.StatusPlaying, st.Status)
	assert.False(t, Epoch().IsZero())
}
