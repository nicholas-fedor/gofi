// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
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
	station := func(codec string, kbps int, variable bool) *radioStation {
		return &radioStation{
			name: "", url: "", genre: "", codec: codec, country: "", kbps: kbps, decoder: audio.DecoderUnknown,
			variable: variable,
		}
	}

	// encoding returns the stream format of a station's stored details.
	encoding := func(codec string, kbps int, variable bool) string {
		stream := stationStream(station(codec, kbps, variable))

		return radioStreamFormat(&stream)
	}

	assert.Empty(t, radioKbpsText(station("", 0, false)))
	assert.Equal(t, "128", radioKbpsText(station("", 128, false)))
	assert.Equal(t, "~900", radioKbpsText(station("", 900, true)))
	assert.Equal(t, "1411", radioKbpsText(station("", 1411, false)), "the column has no room for a separator")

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
		decoder audio.Decoder
	}{
		{"", audio.DecoderUnknown},
		{"✓ native", audio.DecoderNative},
		{"▸ ffmpeg", audio.DecoderFFmpeg},
		{"× needs ffmpeg", audio.DecoderNeedsFFmpeg},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, radioDecoderText(tt.decoder))
	}
}

// TestRadioStyles covers the playing station's name taking the playing color, the other
// columns staying muted or dim, and the cursor row taking the selection colors throughout.
func TestRadioStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := radioBoardStations()[0]
	playing := playback.Item{
		Source: sources.RadioKey, Ref: station.url, Title: station.name, Artist: "", Album: "", Year: 0, Duration: 0,
	}
	none := playback.Item{}

	heard := radioStyles(&station, &playing, pal)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), heard.primary)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, false), heard.marker)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), heard.other)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), heard.country)
	assert.Equal(t, pal.Style(theme.Success, theme.Background, false), heard.decoder)

	quiet := radioStyles(&station, &none, pal)
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), quiet.primary)

	cursor := radioCursorStyles(pal)
	assert.Equal(t, pal.CursorBold, cursor.primary)

	for _, paint := range []any{cursor.other, cursor.country, cursor.decoder, cursor.marker} {
		assert.Equal(t, pal.Cursor, paint)
	}
}

// TestRadioDecoderToken covers the color of each decoder label.
func TestRadioDecoderToken(t *testing.T) {
	t.Parallel()

	// tests lists each decoder and the color of its label.
	tests := []struct {
		want    theme.Token
		decoder audio.Decoder
	}{
		{theme.TextMuted, audio.DecoderUnknown},
		{theme.Success, audio.DecoderNative},
		{theme.Warning, audio.DecoderFFmpeg},
		{theme.Error, audio.DecoderNeedsFFmpeg},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, radioDecoderToken(tt.decoder))
	}
}

// TestRadioPlays covers a station being marked only by the item that streams its URL, and the
// zero item marking none.
func TestRadioPlays(t *testing.T) {
	t.Parallel()

	stations := radioBoardStations()
	playing := playback.Item{
		Source: sources.RadioKey, Ref: radioBoardURL, Title: "", Artist: "", Album: "", Year: 0, Duration: 0,
	}

	assert.True(t, radioPlays(&playing, &stations[0]))
	assert.False(t, radioPlays(&playing, &stations[1]))

	unnamed := radioStation{
		name: "", url: "", genre: "", codec: "", country: "", kbps: 0, decoder: audio.DecoderUnknown, variable: false,
	}
	assert.False(t, radioPlays(&playback.Item{}, &unnamed), "nothing playing marks no station")
}
