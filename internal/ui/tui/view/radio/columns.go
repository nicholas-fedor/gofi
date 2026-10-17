// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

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

// ColumnGap is the space between two columns of a station list, the Radio list's or Browse's.
const ColumnGap = 2

// Station list columns, from the 120x36 Radio board. The columns right of the genre keep to the
// right edge, and the station and genre columns share what they leave as the board does.
const (
	// stationShare is the station column's share of the width the station and the genre share.
	// The board splits 52 cells into 29 and 23.
	stationShare = 29
	// genreShare is the genre column's share.
	genreShare = 23
	// codecWidth is the width of the codec column, which fits HLS/AAC.
	codecWidth = 7
	// kbpsWidth is the width of the bitrate column, which fits ~900.
	kbpsWidth = 4
	// countryWidth is the width of the country column, which fits its title.
	countryWidth = 4
	// decoderWidth is the width of the decoder column, which fits the longest decoder label.
	decoderWidth = 14
)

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
	countryCol := decoderCol - ColumnGap - countryWidth
	kbpsCol := countryCol - ColumnGap - kbpsWidth
	codecCol := kbpsCol - ColumnGap - codecWidth
	stationCol := inside.Col + layout.Margin

	// The station and the genre split what the columns at the right leave, by the board's
	// shares, so the station stays the wider at every width.
	shared := max(codecCol-ColumnGap-ColumnGap-stationCol, 0)
	genreWidth := shared * genreShare / (stationShare + genreShare)
	stationWidth := shared - genreWidth
	genreCol := codecCol - ColumnGap - genreWidth

	return columns{
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		genre:   table.Column{Title: "Genre", Col: genreCol, Width: genreWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: codecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: kbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: countryWidth, AlignRight: false},
		decoder: table.Column{Title: "Decoder", Col: decoderCol, Width: decoderWidth, AlignRight: false},
	}
}
