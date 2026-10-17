// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// radioRowStyles are the styles of one station row.
type radioRowStyles struct {
	// primary styles the station's name.
	primary canvas.Style
	// other styles the genre, the codec and the bitrate.
	other canvas.Style
	// country styles the country code.
	country canvas.Style
	// decoder styles the decoder label.
	decoder canvas.Style
	// marker styles the playing marker.
	marker canvas.Style
	// favorite styles the favorite's mark.
	favorite canvas.Style
}

// radioKbpsText returns a station's bitrate as the list shows it, in a column too narrow for a
// thousands separator.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - string: the bitrate in kbps, such as 128 or ~900 for a variable one, or "" when unknown.
func radioKbpsText(station *radioStation) string {
	if station.kbps <= 0 {
		return ""
	}

	text := strconv.Itoa(station.kbps)
	if station.variable {
		text = format.VariableMark + text
	}

	return text
}

// radioDecoderText returns the decoder label of a stream.
//
// Parameters:
//   - decoder: what decodes the stream.
//
// Returns:
//   - string: the label with its glyph, or "" when the codec is not known.
func radioDecoderText(decoder audio.Decoder) string {
	switch decoder {
	case audio.DecoderNative:
		return "✓ native"
	case audio.DecoderFFmpeg:
		return "▸ ffmpeg"
	case audio.DecoderNeedsFFmpeg:
		return "× needs ffmpeg"
	default:
		return ""
	}
}

// radioStreamFormat returns a stream's codec and bitrate as the NOW STREAMING block shows them,
// such as MP3 128 kbps, or FLAC ~900 kbps for a variable bitrate.
//
// Parameters:
//   - stream: what the stream said about itself, or the station's details in its place.
//
// Returns:
//   - string: the codec and the bitrate, either one alone when the other is not known, or ""
//     when neither is.
func radioStreamFormat(stream *playback.Stream) string {
	var parts []string

	if stream.Format.Codec != "" {
		parts = append(parts, format.Codec(stream.Format.Codec))
	}

	mark := ""
	if stream.Variable {
		mark = format.VariableMark
	}

	if kbps := format.Kbps(stream.Format.Bitrate, mark); kbps != "" {
		parts = append(parts, kbps)
	}

	return strings.Join(parts, " ")
}

// stationStream returns a station's stored details as its stream would report them, for a
// station whose stream has said nothing yet.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - playback.Stream: the station's genre, codec, bitrate and whether its bitrate varies.
func stationStream(station *radioStation) playback.Stream {
	return playback.Stream{
		Name: station.name, Genre: station.genre, Description: "",
		Format:   playback.Format{Codec: station.codec, BitDepth: 0, SampleRate: 0, Bitrate: station.kbps},
		Variable: station.variable, ICY: false,
	}
}

// drawRadioMarker draws a station row's marker cell: the playing marker on the station that plays,
// or else the favorite's mark on a favorite.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the marker cell's column.
//   - row: the canvas row to draw on.
//   - playing: whether the station plays.
//   - favorite: whether the station is a favorite.
//   - styles: the row's styles.
func drawRadioMarker(cv *canvas.Canvas, col, row int, playing, favorite bool, styles *radioRowStyles) {
	switch {
	case playing:
		cv.Text(col, row, style.GlyphPlaying, styles.marker, 1)
	case favorite:
		cv.Text(col, row, style.GlyphFavorite, styles.favorite, 1)
	default:
		// The marker cell stays blank.
	}
}

// radioStyles returns the styles of a station row away from the cursor. The playing station's
// name takes the playing color, as a playing album's does, and the decoder label is colored by
// whether the stream plays.
//
// Parameters:
//   - station: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - radioRowStyles: the row's styles.
func radioStyles(station *radioStation, playing *playback.Item, pal *style.Palette) radioRowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Note: nil, Playing: radioPlays(playing, station), Pending: false, Favorite: station.favorite,
	}, pal)

	return radioRowStyles{
		primary:  plain.Primary,
		other:    plain.Other,
		country:  pal.Style(theme.TextDim, theme.Background, false),
		decoder:  pal.Style(radioDecoderToken(station.decoder), theme.Background, false),
		marker:   plain.Marker,
		favorite: plain.Favorite,
	}
}

// radioCursorStyles returns the styles of the station row under the cursor, which takes the
// selection colors throughout.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - radioRowStyles: the row's styles.
func radioCursorStyles(pal *style.Palette) radioRowStyles {
	selected := table.CursorStyles(pal)

	return radioRowStyles{
		primary:  selected.Primary,
		other:    selected.Other,
		country:  selected.Other,
		decoder:  selected.Other,
		marker:   selected.Marker,
		favorite: selected.Favorite,
	}
}

// radioDecoderToken returns the color of a decoder label.
//
// Parameters:
//   - decoder: what decodes the stream.
//
// Returns:
//   - theme.Token: success when gofi decodes the stream, warning when ffmpeg does, error when
//     ffmpeg is needed and missing, and muted text otherwise.
func radioDecoderToken(decoder audio.Decoder) theme.Token {
	switch decoder {
	case audio.DecoderNative:
		return theme.Success
	case audio.DecoderFFmpeg:
		return theme.Warning
	case audio.DecoderNeedsFFmpeg:
		return theme.Error
	default:
		return theme.TextMuted
	}
}

// radioPlays reports whether the current item plays a station.
//
// Parameters:
//   - playing: the current station's item, or the zero item.
//   - station: the station of a row.
//
// Returns:
//   - bool: whether the item streams the station's URL.
func radioPlays(playing *playback.Item, station *radioStation) bool {
	return playing.Ref != "" && playing.Ref == station.url
}
