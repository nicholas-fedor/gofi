// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestRadioCells covers the bitrate column without a thousands separator, the stream format of
// the NOW STREAMING block from a station's stored details, with the codec cased as the board
// shows it, and the decoder texts.
func TestRadioCells(t *testing.T) {
	t.Parallel()

	// station builds a station with a codec and a bitrate.
	station := func(codec string, kbps int, variable bool) *Station {
		return &Station{
			Name: "", URL: "", Genre: "", Codec: codec, Country: "", Kbps: kbps, Decoder: ffmpeg.SupportUnknown,
			Variable: variable,
		}
	}

	// encoding returns the stream format of a station's stored details.
	encoding := func(codec string, kbps int, variable bool) string {
		stream := stationStream(station(codec, kbps, variable))

		return streamFormat(&stream)
	}

	assert.Empty(t, kbpsText(station("", 0, false)))
	assert.Equal(t, "128", kbpsText(station("", 128, false)))
	assert.Equal(t, "~900", kbpsText(station("", 900, true)))
	assert.Equal(t, "1411", kbpsText(station("", 1411, false)), "the column has no room for a separator")

	assert.Equal(t, "MP3 128 kbps", encoding("MP3", 128, false))
	assert.Equal(t, "FLAC ~900 kbps", encoding("FLAC", 900, true))
	assert.Equal(t, "Vorbis 128 kbps", encoding("VORBIS", 128, false))
	assert.Equal(t, "FLAC 1,411 kbps", encoding("FLAC", 1411, false))
	assert.Equal(t, "AAC", encoding("AAC", 0, false))
	assert.Equal(t, "64 kbps", encoding("", 64, false))
	assert.Empty(t, encoding("", 0, false))

	// tests lists each decoder and its label.
	tests := []struct {
		want    string
		decoder ffmpeg.Support
	}{
		{"", ffmpeg.SupportUnknown},
		{"✓ native", ffmpeg.SupportNative},
		{"▸ ffmpeg", ffmpeg.SupportFFmpeg},
		{"× needs ffmpeg", ffmpeg.SupportNeedsFFmpeg},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, decoderText(tt.decoder))
	}
}

// TestRadioStyles covers the playing station's name taking the playing color, the other
// columns staying muted or dim, and the cursor row taking the selection colors throughout.
func TestRadioStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := boardStations()[0]
	playing := playback.Item{
		Source: sources.RadioKey, Ref: station.URL, Title: station.Name, Artist: "", Album: "", Year: 0, Duration: 0,
	}
	none := playback.Item{}

	heard := plainStyles(&station, &playing, pal)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), heard.Primary)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, false), heard.Marker)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), heard.Other)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), heard.Country)
	assert.Equal(t, pal.Style(theme.Success, theme.Background, false), heard.Decoder)

	quiet := plainStyles(&station, &none, pal)
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), quiet.Primary)

	cursor := CursorStyles(pal)
	assert.Equal(t, pal.CursorBold, cursor.Primary)

	for _, paint := range []any{cursor.Other, cursor.Country, cursor.Decoder, cursor.Marker} {
		assert.Equal(t, pal.Cursor, paint)
	}
}

// TestRadioDecoderToken covers the color of each decoder label.
func TestRadioDecoderToken(t *testing.T) {
	t.Parallel()

	// tests lists each decoder and the color of its label.
	tests := []struct {
		want    theme.Token
		decoder ffmpeg.Support
	}{
		{theme.TextMuted, ffmpeg.SupportUnknown},
		{theme.Success, ffmpeg.SupportNative},
		{theme.Warning, ffmpeg.SupportFFmpeg},
		{theme.Error, ffmpeg.SupportNeedsFFmpeg},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, decoderToken(tt.decoder))
	}
}

// TestRadioPlays covers a station being marked only by the item that streams its URL, and the
// zero item marking none.
func TestRadioPlays(t *testing.T) {
	t.Parallel()

	listed := boardStations()
	playing := playback.Item{
		Source: sources.RadioKey, Ref: designtest.RadioStream, Title: "", Artist: "", Album: "", Year: 0, Duration: 0,
	}

	assert.True(t, plays(&playing, &listed[0]))
	assert.False(t, plays(&playing, &listed[1]))

	unnamed := Station{
		Name: "", URL: "", Genre: "", Codec: "", Country: "", Kbps: 0, Decoder: ffmpeg.SupportUnknown, Variable: false,
	}
	assert.False(t, plays(&playback.Item{}, &unnamed), "nothing playing marks no station")
}
