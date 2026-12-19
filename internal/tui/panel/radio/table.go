// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// rowStyles are the styles of one station row: the table's, with the country and decoder
// columns of the Radio list.
type rowStyles struct { // betteralign:ignore // The lint rule for embedded fields puts the table's styles first.
	table.Styles

	// country styles the country code.
	country canvas.Style
	// decoder styles the decoder label.
	decoder canvas.Style
}

// columns are the columns of the station list, left to right.
type columns struct {
	// station is the station's name.
	station table.Column
	// genre is the station's genre.
	genre table.Column
	// codec is the stream's codec.
	codec table.Column
	// kbps is the stream's bitrate, right-aligned.
	kbps table.Column
	// country is the station's country code.
	country table.Column
	// decoder is what decodes the stream.
	decoder table.Column
}

// Station list columns, from the 120x36 Radio board. The columns right of the genre keep to the
// right edge, and the station and genre columns share what they leave as the board does.
const (
	// stationShare is the station column's share of the width the station and the genre share.
	// The board splits 52 cells into 29 and 23.
	stationShare = 29
	// genreShare is the genre column's share.
	genreShare = 23
	// codecWidth is the width of the codec column, which fits a label of up to seven cells, such
	// as Vorbis or FLAC. A longer label is cut to fit.
	codecWidth = 7
	// kbpsWidth is the width of the bitrate column, which fits ~900.
	kbpsWidth = 4
	// countryWidth is the width of the country column, which fits its title.
	countryWidth = 4
	// decoderWidth is the width of the decoder column, which fits the longest decoder label.
	decoderWidth = 14
)

// cursorStyles returns the styles of the station row under the cursor, which takes the selection
// colors throughout.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func cursorStyles(pal *style.Palette) rowStyles {
	selected := table.CursorStyles(pal)

	return rowStyles{Styles: selected, country: selected.Other, decoder: selected.Other}
}

// failedStyles returns the styles of a station that would not play: dim throughout, with the
// failed mark in error.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func failedStyles(pal *style.Palette) rowStyles {
	failed := table.FailedStyles(pal)

	return rowStyles{Styles: failed, country: failed.Other, decoder: failed.Other}
}

// kbpsText returns a station's bitrate as the list shows it, in a column too narrow for a
// thousands separator.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - string: the bitrate in kbps, such as 128 or ~900 for a variable one, or "" when unknown.
func kbpsText(station *listedStation) string {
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
func decoderText(decoder ffmpeg.Support) string {
	switch decoder {
	case ffmpeg.SupportNative:
		return "✓ native"
	case ffmpeg.SupportFFmpeg:
		return "▸ ffmpeg"
	case ffmpeg.SupportNeedsFFmpeg:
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
func streamFormat(stream *audio.Live) string {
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
//   - audio.Live: the station's genre, codec, bitrate and whether its bitrate varies.
func stationStream(station *listedStation) audio.Live {
	return audio.Live{
		Name: station.Name, Genre: station.Genre, Description: "",
		Format:   audio.Format{Codec: station.Codec, BitDepth: 0, SampleRate: 0, Bitrate: station.Kbps},
		Variable: station.Variable, ICY: false,
	}
}

// plainStyles returns the styles of a station row away from the cursor. The playing station's
// name takes the playing color, as a playing album's does. The decoder label is colored by
// whether the stream plays.
//
// Parameters:
//   - station: the station.
//   - playing: the current station's item, or the zero item.
//   - pal: the styles to draw with.
//
// Returns:
//   - rowStyles: the row's styles.
func plainStyles(station *listedStation, playing *queue.Item, pal *style.Palette) rowStyles {
	plain := table.PlainStyles(&table.Row{
		Cells: nil, Tag: "", Note: nil, Playing: stations.PlaysStream(playing, station.URL), Pending: false,
		Favorite: station.Favorite, Failed: false, Selected: false,
	}, pal)

	return rowStyles{
		Styles:  plain,
		country: pal.Style(theme.TextDim, theme.Background, false),
		decoder: pal.Style(decoderToken(station.Decoder), theme.Background, false),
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
//   - table.Row: what the marker cell marks.
//   - rowStyles: the row's styles.
func rowLook(
	station *listedStation, playing *queue.Item, failed map[string]bool, pal *style.Palette,
) (table.Row, rowStyles) {
	plays := stations.PlaysStream(playing, station.URL)
	marks := table.Row{
		Cells: nil, Tag: "", Note: nil, Playing: plays, Pending: false, Favorite: station.Favorite,
		Failed: !plays && failed[station.URL], Selected: false,
	}

	if marks.Failed {
		return marks, failedStyles(pal)
	}

	return marks, plainStyles(station, playing, pal)
}

// decoderToken returns the color of a decoder label.
//
// Parameters:
//   - decoder: what decodes the stream.
//
// Returns:
//   - theme.Token: success when gofi decodes the stream, and warning when ffmpeg does. It is
//     error when ffmpeg is needed and missing, and muted text otherwise.
func decoderToken(decoder ffmpeg.Support) theme.Token {
	switch decoder {
	case ffmpeg.SupportNative:
		return theme.Success
	case ffmpeg.SupportFFmpeg:
		return theme.Warning
	case ffmpeg.SupportNeedsFFmpeg:
		return theme.Error
	default:
		return theme.TextMuted
	}
}

// layoutColumns places the columns of the station list inside a panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - columns: the columns.
func layoutColumns(inside *layout.Rect) columns {
	// The decoder ends one cell before the border, as the rule below the header does.
	decoderCol := inside.Col + inside.Width - 1 - decoderWidth
	countryCol := decoderCol - table.StationGap - countryWidth
	kbpsCol := countryCol - table.StationGap - kbpsWidth
	codecCol := kbpsCol - table.StationGap - codecWidth
	stationCol := inside.Col + layout.Margin

	// The station and the genre split what the columns at the right leave, by the board's
	// shares, which makes the station the wider at every width.
	shared := max(codecCol-table.StationGap-table.StationGap-stationCol, 0)
	genreWidth := shared * genreShare / (stationShare + genreShare)
	stationWidth := shared - genreWidth
	genreCol := codecCol - table.StationGap - genreWidth

	return columns{
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		genre:   table.Column{Title: "Genre", Col: genreCol, Width: genreWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: codecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: kbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: countryWidth, AlignRight: false},
		decoder: table.Column{Title: "Decoder", Col: decoderCol, Width: decoderWidth, AlignRight: false},
	}
}
