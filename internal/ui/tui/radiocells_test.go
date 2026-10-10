// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestRadioCells covers the bitrate, the stream format and the decoder texts.
func TestRadioCells(t *testing.T) {
	t.Parallel()

	// station builds a station with a codec and a bitrate.
	station := func(codec string, kbps int, variable bool) *radioStation {
		return &radioStation{
			name: "", url: "", genre: "", codec: codec, country: "", kbps: kbps, decoder: radioDecoderUnknown,
			variable: variable,
		}
	}

	assert.Empty(t, radioKbpsText(station("", 0, false)))
	assert.Equal(t, "128", radioKbpsText(station("", 128, false)))
	assert.Equal(t, "~900", radioKbpsText(station("", 900, true)))

	assert.Equal(t, "MP3 128 kbps", radioStreamFormat(station("MP3", 128, false)))
	assert.Equal(t, "FLAC ~900 kbps", radioStreamFormat(station("FLAC", 900, true)))
	assert.Equal(t, "AAC", radioStreamFormat(station("AAC", 0, false)))
	assert.Equal(t, "64 kbps", radioStreamFormat(station("", 64, false)))
	assert.Empty(t, radioStreamFormat(station("", 0, false)))

	// tests lists each decoder and its label.
	tests := []struct {
		want    string
		decoder radioDecoder
	}{
		{"", radioDecoderUnknown},
		{"✓ native", radioDecoderNative},
		{"▸ ffmpeg", radioDecoderFFmpeg},
		{"× needs ffmpeg", radioDecoderNeedsFFmpeg},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, radioDecoderText(tt.decoder))
	}
}

// TestRadioStyles covers the playing station's name taking the playing color, the other
// columns staying muted or dim, and the cursor row taking the selection colors throughout.
func TestRadioStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	station := radioBoardStations()[0]
	playing := playback.Item{
		Source: radio.Name, Ref: station.url, Title: station.name, Artist: "", Album: "", Year: 0, Duration: 0,
	}
	none := playback.Item{}

	heard := radioStyles(&station, &playing, pal)
	assert.Equal(t, pal.style(theme.Playing, theme.Background, true), heard.primary)
	assert.Equal(t, pal.style(theme.Playing, theme.Background, false), heard.marker)
	assert.Equal(t, pal.style(theme.TextMuted, theme.Background, false), heard.other)
	assert.Equal(t, pal.style(theme.TextDim, theme.Background, false), heard.country)
	assert.Equal(t, pal.style(theme.Success, theme.Background, false), heard.decoder)

	quiet := radioStyles(&station, &none, pal)
	assert.Equal(t, pal.style(theme.Text, theme.Background, false), quiet.primary)

	cursor := radioCursorStyles(pal)
	assert.Equal(t, pal.cursorBold, cursor.primary)

	for _, style := range []any{cursor.other, cursor.country, cursor.decoder, cursor.marker} {
		assert.Equal(t, pal.cursor, style)
	}
}

// TestRadioDecoderToken covers the color of each decoder label.
func TestRadioDecoderToken(t *testing.T) {
	t.Parallel()

	// tests lists each decoder and the color of its label.
	tests := []struct {
		want    theme.Token
		decoder radioDecoder
	}{
		{theme.TextMuted, radioDecoderUnknown},
		{theme.Success, radioDecoderNative},
		{theme.Warning, radioDecoderFFmpeg},
		{theme.Error, radioDecoderNeedsFFmpeg},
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
		Source: radio.Name, Ref: radioBoardURL, Title: "", Artist: "", Album: "", Year: 0, Duration: 0,
	}

	assert.True(t, radioPlays(&playing, &stations[0]))
	assert.False(t, radioPlays(&playing, &stations[1]))

	unnamed := radioStation{
		name: "", url: "", genre: "", codec: "", country: "", kbps: 0, decoder: radioDecoderUnknown, variable: false,
	}
	assert.False(t, radioPlays(&playback.Item{}, &unnamed), "nothing playing marks no station")
}
