// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browse

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// browseColumns are the browseColumns of Browse's station list, left to right.
type browseColumns struct {
	// station is the station's name.
	station table.Column
	// codec is the stream's codec.
	codec table.Column
	// kbps is the stream's bitrate, right-aligned.
	kbps table.Column
	// country is the station's country code.
	country table.Column
	// tags are the station's tags.
	tags table.Column
	// votes counts the station's votes, right-aligned.
	votes table.Column
}

// Browse list browseColumns, from the 120x36 Browse board. The codec, bitrate, country and votes keep
// their widths, and the station and the tags share what they leave as the board does.
const (
	// nameGap is the space between a station's name and its codec, one cell on the board.
	nameGap = 1
	// browseCodecWidth is the width of the codec column, which fits AAC+.
	browseCodecWidth = 5
	// browseKbpsWidth is the width of the bitrate column, which fits 1441.
	browseKbpsWidth = 4
	// browseCountryWidth is the width of the country column, which fits its title.
	browseCountryWidth = 4
	// votesWidth is the width of the votes column, which fits 9,999,999.
	votesWidth = 9
	// browseStationShare is the station column's share of the width the station and the tags share.
	// The board splits 60 cells into 34 and 26.
	browseStationShare = 17
	// tagsShare is the tags column's share.
	tagsShare = 13
	// hlsCopy names the codec of a stream sent over HLS, whose codec the directory does not know.
	hlsCopy = "HLS"
	// unknownCodec is how the directory names a codec it does not know.
	unknownCodec = "UNKNOWN"
	// tagsJoin joins a station's tags.
	tagsJoin = ", "
)

// browseLayoutColumns places the browseColumns of Browse's station list inside its panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - columns: the browseColumns.
func browseLayoutColumns(inside *layout.Rect) browseColumns {
	// The votes end one cell before the border, as the rule below the header does.
	votesCol := inside.Col + inside.Width - 1 - votesWidth
	stationCol := inside.Col + layout.Margin
	fixed := nameGap + browseCodecWidth + table.StationGap + browseKbpsWidth + table.StationGap + browseCountryWidth +
		table.StationGap

	shared := max(votesCol-table.StationGap-stationCol-fixed, 0)
	tagsWidth := shared * tagsShare / (browseStationShare + tagsShare)
	stationWidth := shared - tagsWidth

	codecCol := stationCol + stationWidth + nameGap
	kbpsCol := codecCol + browseCodecWidth + table.StationGap
	countryCol := kbpsCol + browseKbpsWidth + table.StationGap
	tagsCol := countryCol + browseCountryWidth + table.StationGap

	return browseColumns{
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: browseCodecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: browseKbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: browseCountryWidth, AlignRight: false},
		tags:    table.Column{Title: "Tags", Col: tagsCol, Width: tagsWidth, AlignRight: false},
		votes:   table.Column{Title: "Votes", Col: votesCol, Width: votesWidth, AlignRight: true},
	}
}

// all returns the browseColumns, left to right.
//
// Returns:
//   - []table.Column: the browseColumns.
func (c *browseColumns) all() []table.Column {
	return []table.Column{c.station, c.codec, c.kbps, c.country, c.tags, c.votes}
}

// codecText returns a station's codec as Browse lists it. It is the codec as the directory names
// it, or HLS for a stream sent over HLS. It is nothing when the directory does not know it.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - string: the codec, such as AAC+, or "".
func codecText(found *directory.Station) string {
	switch {
	case found.HLS:
		return hlsCopy
	case strings.EqualFold(found.Codec, unknownCodec):
		return ""
	default:
		return found.Codec
	}
}

// browseKbpsText returns a station's bitrate as Browse lists it.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - string: the bitrate in kbps, or "" when the directory does not know it.
func browseKbpsText(found *directory.Station) string {
	if found.Bitrate <= 0 {
		return ""
	}

	return strconv.Itoa(found.Bitrate)
}

// tagsText returns a station's tags as Browse lists them, joined by commas. It cuts them short
// with an ellipsis as [canvas.Fit] does, leaving out the comma and the space a cut would end on.
//
// Parameters:
//   - tags: the station's tags, most telling first.
//   - width: the column's width.
//
// Returns:
//   - string: the tags.
func tagsText(tags []string, width int) string {
	return fitCut(strings.Join(tags, tagsJoin), width, tagsJoin)
}

// fitCut fits text to width cells as [canvas.Fit] does. It leaves out the characters of trim
// that a cut text would end on before its ellipsis, as the Browse board cuts its names and tags.
//
// Parameters:
//   - text: the text.
//   - width: the most cells the result may take.
//   - trim: the characters a cut text does not end on, such as a space.
//
// Returns:
//   - string: text when it fits, or its start and an ellipsis.
func fitCut(text string, width int, trim string) string {
	if canvas.Width(text) <= width || width <= 0 {
		return canvas.Fit(text, width)
	}

	cut := strings.TrimRight(strings.TrimSuffix(canvas.Fit(text, width), style.GlyphPending), trim)

	return cut + style.GlyphPending
}
