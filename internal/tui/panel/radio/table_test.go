// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestRadioCells covers the text of the station cells:
//   - the bitrate column, without a thousands separator.
//   - the stream format of the NOW STREAMING block from a station's stored details, with the codec
//     cased as the board shows it.
//   - the decoder texts.
func TestRadioCells(t *testing.T) {
	t.Parallel()

	// station builds a station with a codec and a bitrate.
	station := func(codec string, kbps int, variable bool) *listedStation {
		return &listedStation{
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

// TestRadioStyles covers the styles of the station rows:
//   - the playing station's name takes the playing color.
//   - the other columns are muted or dim.
//   - the cursor row takes the selection colors throughout.
func TestRadioStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	station := boardStations()[0]
	playing := queue.Item{
		Source: source.RadioKey, Ref: station.URL, Title: station.Name, Artist: "", Album: "", Year: 0, Duration: 0,
	}
	none := queue.Item{}

	heard := plainStyles(&station, &playing, pal)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, true), heard.Primary)
	assert.Equal(t, pal.Style(theme.Playing, theme.Background, false), heard.Marker)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), heard.Other)
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), heard.country)
	assert.Equal(t, pal.Style(theme.Success, theme.Background, false), heard.decoder)

	quiet := plainStyles(&station, &none, pal)
	assert.Equal(t, pal.Style(theme.Text, theme.Background, false), quiet.Primary)

	cursor := cursorStyles(pal)
	assert.Equal(t, pal.CursorBold, cursor.Primary)

	for _, paint := range []any{cursor.Other, cursor.country, cursor.decoder, cursor.Marker} {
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

// TestRadioLayoutShares covers the station and genre columns sharing what the columns at the right
// leave, by the 120x36 board's 29 to 23 split.
//
// At 120 columns they take the board's widths. At 80 and 200 the station stays the wider, where a
// fixed genre would squeeze it or waste the room.
func TestRadioLayoutShares(t *testing.T) {
	t.Parallel()

	// tests lists each panel inside with the widths of the station and genre columns.
	tests := []struct {
		// name names the case.
		name string
		// inside is the inside of the panel.
		inside layout.Rect
		// station and genre are the columns' widths.
		station, genre int
	}{
		{name: "120x36 board", inside: layout.Rect{Col: 24, Row: 2, Width: 94, Height: 30}, station: 29, genre: 23},
		{name: "80x24", inside: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 14}, station: 21, genre: 15},
		{name: "200x50", inside: layout.Rect{Col: 24, Row: 2, Width: 134, Height: 44}, station: 52, genre: 40},
		{name: "too narrow", inside: layout.Rect{Col: 1, Row: 3, Width: 30, Height: 14}, station: 0, genre: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cols := layoutColumns(&tt.inside)
			assert.Equal(t, tt.station, cols.station.Width, "station")
			assert.Equal(t, tt.genre, cols.genre.Width, "genre")
			assert.Equal(t, cols.codec.Col-table.StationGap, cols.genre.Col+cols.genre.Width,
				"the genre ends a gap before the codec")
		})
	}
}
