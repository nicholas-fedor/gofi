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

// firstStationRow is the Radio panel's row of its first station, below its border, header and
// rule.
const firstStationRow = 3

// errTest is a failure the tests hand the fakes.
var errTest = errors.New("test failure")

// TestRadioStations covers the Radio board's nine stations and the panel they show in.
//
// Groove Salad streams from the board's stream, and Radio Paradise's bitrate varies. The board
// shows NTS Radio 1 on its cursor row.
func TestRadioStations(t *testing.T) {
	t.Parallel()

	all := BoardStations()
	require.Len(t, all, 9)
	assert.Equal(t, RadioStream, all[0].URL)
	assert.True(t, all[1].Variable)

	panel := Panel()
	region := designtest.Region(t, RadioBoard, &panel)
	assert.Len(t, region, panel.Height)
	assert.Contains(t, region[firstStationRow+RadioCursor], "NTS Radio 1")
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
		{"FLAC", ffmpeg.SupportNative},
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

// TestRadioScreenPlayback covers the whole Radio board's playback state.
//
// Groove Salad streams as the last of 18 queue entries. It is an hour and twelve minutes in. It
// carries its MP3 stream's details.
func TestRadioScreenPlayback(t *testing.T) {
	t.Parallel()

	st := ScreenPlayback()
	require.Len(t, st.Queue, screenQueue)
	assert.Equal(t, uint64(screenFirstID), st.Queue[0].ID)
	assert.Equal(t, uint64(radioEntry), st.Queue[screenQueue-1].ID)

	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, RadioStream, item.Ref)
	assert.Equal(t, screenListening, st.Position)
	assert.Equal(t, "SomaFM: Groove Salad", st.Stream.Name)
	assert.Equal(t, screenKbps, st.Stream.Format.Bitrate)
	assert.True(t, st.Stream.ICY)
}
