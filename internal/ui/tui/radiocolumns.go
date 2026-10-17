// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "github.com/nicholas-fedor/gofi/internal/ui/tui/layout"

// radioColumns are the columns of the station list, left to right.
type radioColumns struct {
	// station is the station's name.
	station column
	// genre is the station's genre.
	genre column
	// codec is the stream's codec.
	codec column
	// kbps is the stream's bitrate, right-aligned.
	kbps column
	// country is the station's country code.
	country column
	// decoder is what decodes the stream.
	decoder column
}

// Station list columns, from the 120x36 Radio board. The columns right of the genre keep to the
// right edge, and the station and genre columns share what they leave as the board does.
const (
	// radioColumnGap is the space between two columns.
	radioColumnGap = 2
	// radioStationShare is the station column's share of the width the station and the genre
	// share. The board splits 52 cells into 29 and 23.
	radioStationShare = 29
	// radioGenreShare is the genre column's share.
	radioGenreShare = 23
	// radioCodecWidth is the width of the codec column, which fits HLS/AAC.
	radioCodecWidth = 7
	// radioKbpsWidth is the width of the bitrate column, which fits ~900.
	radioKbpsWidth = 4
	// radioCountryWidth is the width of the country column, which fits its title.
	radioCountryWidth = 4
	// radioDecoderWidth is the width of the decoder column, which fits the longest decoder label.
	radioDecoderWidth = 14
)

// radioLayout places the columns of the station list inside a panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - radioColumns: the columns.
func radioLayout(inside *layout.Rect) radioColumns {
	// The decoder ends one cell before the border, as the rule below the header does.
	decoderCol := inside.Col + inside.Width - 1 - radioDecoderWidth
	countryCol := decoderCol - radioColumnGap - radioCountryWidth
	kbpsCol := countryCol - radioColumnGap - radioKbpsWidth
	codecCol := kbpsCol - radioColumnGap - radioCodecWidth
	stationCol := inside.Col + layout.Margin

	// The station and the genre split what the columns at the right leave, by the board's
	// shares, so the station stays the wider at every width.
	shared := max(codecCol-radioColumnGap-radioColumnGap-stationCol, 0)
	genreWidth := shared * radioGenreShare / (radioStationShare + radioGenreShare)
	stationWidth := shared - genreWidth
	genreCol := codecCol - radioColumnGap - genreWidth

	return radioColumns{
		station: column{title: "Station", col: stationCol, width: stationWidth, alignRight: false},
		genre:   column{title: "Genre", col: genreCol, width: genreWidth, alignRight: false},
		codec:   column{title: "Codec", col: codecCol, width: radioCodecWidth, alignRight: false},
		kbps:    column{title: "kbps", col: kbpsCol, width: radioKbpsWidth, alignRight: true},
		country: column{title: "Ctry", col: countryCol, width: radioCountryWidth, alignRight: false},
		decoder: column{title: "Decoder", col: decoderCol, width: radioDecoderWidth, alignRight: false},
	}
}
