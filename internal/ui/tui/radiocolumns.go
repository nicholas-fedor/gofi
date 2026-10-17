// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// radioColumns are the columns of the station list, left to right.
type radioColumns struct {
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
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		genre:   table.Column{Title: "Genre", Col: genreCol, Width: genreWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: radioCodecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: radioKbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: radioCountryWidth, AlignRight: false},
		decoder: table.Column{Title: "Decoder", Col: decoderCol, Width: radioDecoderWidth, AlignRight: false},
	}
}
