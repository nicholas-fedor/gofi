// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// RowStyles are the styles of one station row, of the Radio list or of Browse.
type RowStyles struct {
	// Primary styles the station's name.
	Primary canvas.Style
	// Other styles the genre, the codec and the bitrate.
	Other canvas.Style
	// Country styles the country code.
	Country canvas.Style
	// Decoder styles the decoder label.
	Decoder canvas.Style
	// Marker styles the playing marker.
	Marker canvas.Style
	// Favorite styles the favorite's mark.
	Favorite canvas.Style
	// Failed styles the mark of a station that would not play.
	Failed canvas.Style
}

// RowMarks is what a station row's marker cell may mark, which [DrawMarker] picks one of.
type RowMarks struct {
	// Playing reports whether the station plays.
	Playing bool
	// Failed reports whether the station would not play.
	Failed bool
	// Favorite reports whether the station is a favorite.
	Favorite bool
}

// CursorStyles returns the styles of the station row under the cursor, which takes the selection
// colors throughout.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - RowStyles: the row's styles.
func CursorStyles(pal *style.Palette) RowStyles {
	selected := table.CursorStyles(pal)

	return RowStyles{
		Primary:  selected.Primary,
		Other:    selected.Other,
		Country:  selected.Other,
		Decoder:  selected.Other,
		Marker:   selected.Marker,
		Favorite: selected.Favorite,
		Failed:   selected.Marker,
	}
}

// FailedStyles returns the styles of a station row away from the cursor whose station would not
// play: its text takes the dim color, and its mark the error color.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - RowStyles: the row's styles.
func FailedStyles(pal *style.Palette) RowStyles {
	dim := pal.Style(theme.TextDim, theme.Background, false)

	return RowStyles{
		Primary: dim, Other: dim, Country: dim, Decoder: dim, Marker: dim, Favorite: dim,
		Failed: pal.Style(theme.Error, theme.Background, false),
	}
}

// DrawMarker draws a station row's marker cell: the playing marker on the station that plays, the
// failed mark on a station that would not play, or else the favorite's mark on a favorite.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the marker cell's column.
//   - row: the canvas row to draw on.
//   - marks: what the cell may mark.
//   - styles: the row's styles.
func DrawMarker(cv *canvas.Canvas, col, row int, marks RowMarks, styles *RowStyles) {
	switch {
	case marks.Playing:
		cv.Text(col, row, style.GlyphPlaying, styles.Marker, 1)
	case marks.Failed:
		cv.Text(col, row, style.GlyphFailed, styles.Failed, 1)
	case marks.Favorite:
		cv.Text(col, row, style.GlyphFavorite, styles.Favorite, 1)
	default:
		// The marker cell stays blank.
	}
}

// kbpsText returns a station's bitrate as the list shows it, in a column too narrow for a
// thousands separator.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - string: the bitrate in kbps, such as 128 or ~900 for a variable one, or "" when unknown.
func kbpsText(station *Station) string {
	if station.Kbps <= 0 {
		return ""
	}

	text := strconv.Itoa(station.Kbps)
	if station.Variable {
		text = format.VariableMark + text
	}

	return text
}

// decoderText returns the decoder label of a stream.
//
// Parameters:
//   - decoder: what decodes the stream.
//
// Returns:
//   - string: the label with its glyph, or "" when the codec is not known.
func decoderText(decoder audio.Decoder) string {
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

// streamFormat returns a stream's codec and bitrate as the NOW STREAMING block shows them, such
// as MP3 128 kbps, or FLAC ~900 kbps for a variable bitrate.
//
// Parameters:
//   - stream: what the stream said about itself, or the station's details in its place.
//
// Returns:
//   - string: the codec and the bitrate, either one alone when the other is not known, or ""
//     when neither is.
func streamFormat(stream *playback.Stream) string {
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
func stationStream(station *Station) playback.Stream {
	return playback.Stream{
		Name: station.Name, Genre: station.Genre, Description: "",
		Format:   media.Format{Codec: station.Codec, BitDepth: 0, SampleRate: 0, Bitrate: station.Kbps},
		Variable: station.Variable, ICY: false,
	}
}

// plainStyles returns the styles of a station row away from the cursor. The playing station's
// name takes the playing color, as a playing album's does, and the decoder label is colored by
// whether the stream plays.
//
// Parameters:
//   - station: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - RowStyles: the row's styles.
func plainStyles(station *Station, playing *playback.Item, pal *style.Palette) RowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Note: nil, Playing: plays(playing, station), Pending: false, Favorite: station.Favorite,
	}, pal)

	return RowStyles{
		Primary:  plain.Primary,
		Other:    plain.Other,
		Country:  pal.Style(theme.TextDim, theme.Background, false),
		Decoder:  pal.Style(decoderToken(station.Decoder), theme.Background, false),
		Marker:   plain.Marker,
		Favorite: plain.Favorite,
		Failed:   pal.Style(theme.Error, theme.Background, false),
	}
}

// rowLook returns what a station row of the list marks, and the styles it draws with away from
// the cursor. A station that would not play shows the failed mark and dims, unless it plays.
//
// Parameters:
//   - station: the station.
//   - playing: the current station's item, or the zero item.
//   - failed: the stream addresses of the stations that would not play.
//   - pal: the styles to draw with.
//
// Returns:
//   - RowMarks: what the marker cell marks.
//   - RowStyles: the row's styles.
func rowLook(
	station *Station, playing *playback.Item, failed map[string]bool, pal *style.Palette,
) (RowMarks, RowStyles) {
	marks := RowMarks{Playing: plays(playing, station), Failed: false, Favorite: station.Favorite}

	marks.Failed = !marks.Playing && failed[station.URL]

	if marks.Failed {
		return marks, FailedStyles(pal)
	}

	return marks, plainStyles(station, playing, pal)
}

// decoderToken returns the color of a decoder label.
//
// Parameters:
//   - decoder: what decodes the stream.
//
// Returns:
//   - theme.Token: success when gofi decodes the stream, warning when ffmpeg does, error when
//     ffmpeg is needed and missing, and muted text otherwise.
func decoderToken(decoder audio.Decoder) theme.Token {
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

// plays reports whether the current item plays a station.
//
// Parameters:
//   - playing: the current station's item, or the zero item.
//   - station: the station of a row.
//
// Returns:
//   - bool: whether the item streams the station's URL.
func plays(playing *playback.Item, station *Station) bool {
	return playing.Ref != "" && playing.Ref == station.URL
}
