// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// browseColumns are the columns of Browse's station list, left to right.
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

// Browse list columns, from the 120x36 Browse board. The codec, bitrate, country and votes keep
// their widths, and the station and the tags share what they leave as the board does.
const (
	// browseNameGap is the space between a station's name and its codec, one cell on the board.
	browseNameGap = 1
	// browseCodecWidth is the width of the codec column, which fits AAC+.
	browseCodecWidth = 5
	// browseKbpsWidth is the width of the bitrate column, which fits 1441.
	browseKbpsWidth = 4
	// browseCountryWidth is the width of the country column, which fits its title.
	browseCountryWidth = 4
	// browseVotesWidth is the width of the votes column, which fits 9,999,999.
	browseVotesWidth = 9
	// browseStationShare is the station column's share of the width the station and the tags
	// share. The board splits 60 cells into 34 and 26.
	browseStationShare = 17
	// browseTagsShare is the tags column's share.
	browseTagsShare = 13
	// hlsCopy names the codec of a stream sent over HLS, whose codec the directory does not know.
	hlsCopy = "HLS"
	// unknownCodec is how the directory names a codec it does not know.
	unknownCodec = "UNKNOWN"
	// tagsJoin joins a station's tags.
	tagsJoin = ", "
)

// browseLayout places the columns of Browse's station list inside its panel.
//
// Parameters:
//   - inside: the inside of the panel.
//
// Returns:
//   - browseColumns: the columns.
func browseLayout(inside *layout.Rect) browseColumns {
	// The votes end one cell before the border, as the rule below the header does.
	votesCol := inside.Col + inside.Width - 1 - browseVotesWidth
	stationCol := inside.Col + layout.Margin
	fixed := browseNameGap + browseCodecWidth + radioColumnGap + browseKbpsWidth + radioColumnGap +
		browseCountryWidth + radioColumnGap

	shared := max(votesCol-radioColumnGap-stationCol-fixed, 0)
	tagsWidth := shared * browseTagsShare / (browseStationShare + browseTagsShare)
	stationWidth := shared - tagsWidth

	codecCol := stationCol + stationWidth + browseNameGap
	kbpsCol := codecCol + browseCodecWidth + radioColumnGap
	countryCol := kbpsCol + browseKbpsWidth + radioColumnGap
	tagsCol := countryCol + browseCountryWidth + radioColumnGap

	return browseColumns{
		station: table.Column{Title: "Station", Col: stationCol, Width: stationWidth, AlignRight: false},
		codec:   table.Column{Title: "Codec", Col: codecCol, Width: browseCodecWidth, AlignRight: false},
		kbps:    table.Column{Title: "kbps", Col: kbpsCol, Width: browseKbpsWidth, AlignRight: true},
		country: table.Column{Title: "Ctry", Col: countryCol, Width: browseCountryWidth, AlignRight: false},
		tags:    table.Column{Title: "Tags", Col: tagsCol, Width: tagsWidth, AlignRight: false},
		votes:   table.Column{Title: "Votes", Col: votesCol, Width: browseVotesWidth, AlignRight: true},
	}
}

// all returns the columns, left to right.
//
// Returns:
//   - []table.Column: the columns.
func (c *browseColumns) all() []table.Column {
	return []table.Column{c.station, c.codec, c.kbps, c.country, c.tags, c.votes}
}

// browseCodecText returns a station's codec as Browse lists it: as the directory names it, HLS
// for a stream sent over HLS, or nothing when the directory does not know it.
//
// Parameters:
//   - found: the station.
//
// Returns:
//   - string: the codec, such as AAC+, or "".
func browseCodecText(found *browser.Station) string {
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
func browseKbpsText(found *browser.Station) string {
	if found.Bitrate <= 0 {
		return ""
	}

	return strconv.Itoa(found.Bitrate)
}

// browseTagsText returns a station's tags as Browse lists them, joined by commas, and cut short
// as fitCut cuts them, leaving out the comma and the space a cut would end on.
//
// Parameters:
//   - tags: the station's tags, most telling first.
//   - width: the column's width.
//
// Returns:
//   - string: the tags.
func browseTagsText(tags []string, width int) string {
	return fitCut(strings.Join(tags, tagsJoin), width, tagsJoin)
}

// fitCut fits text to width cells as [canvas.Fit] does, and leaves out the characters of trim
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
