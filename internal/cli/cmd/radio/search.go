// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	radioflags "github.com/nicholas-fedor/gofi/internal/cli/flags/radio"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
)

// Search limits and the table's columns.
const (
	// maxLimit is the most stations a search shows, or entries a list does.
	maxLimit = 1000
	// shownName is the most characters of a name the table shows.
	shownName = 40
	// shownTags is the most characters of the tags the table shows.
	shownTags = 32
	// tagsShown is how many tags the table shows of a station.
	tagsShown = 3
	// countryCodeLength is the length of a country code, which a country criterion may be.
	countryCodeLength = 2
)

var (
	// errBadOrder is returned for a sort that is not votes, clicks, or name.
	errBadOrder = errors.New("stations sort by votes, clicks, or name")
	// errBadLimit is returned for a limit out of range.
	errBadLimit = errors.New("limits must be from 1 to 1000")
)

// searchStations finds the working stations radio-browser.info lists that match a search.
//
// It writes a table of them: the name, codec, bitrate, country code, first tags, and a short ID
// that gofi radio add --from-browser takes. A search without criteria lists the stations with the
// most votes, or those started most in the last day when sorted by clicks. The IDs are remembered
// for the next add.
//
// Parameters:
//   - ctx: bounds the requests.
//   - out: where the table goes.
//   - finder: finds the stations and remembers them.
//   - name: the words of the station's name, or "".
//   - searchFlags: the criteria, the sort, and the limit.
//
// Returns:
//   - error: a refusal of the order or the limit, the directory's failure, or the write or remember
//     failure.
func searchStations(
	ctx context.Context, out io.Writer, finder directory.Finder, name string, searchFlags *radioflags.SearchFlags,
) error {
	query, err := queryOf(name, searchFlags)
	if err != nil {
		return err
	}

	found, err := finder.Search(ctx, query)
	if err != nil {
		return err //nolint:wrapcheck // The directory's errors say what failed.
	}

	if len(found) == 0 {
		return output.Line(out, "No stations found.\n")
	}

	err = writeStations(out, found)
	if err != nil {
		return err
	}

	return finder.Remember(found) //nolint:wrapcheck // The finder's errors say what failed.
}

// queryOf turns a search into the directory's query, with votes and clicks sorted most first and a
// two-letter country taken as a country code.
//
// Parameters:
//   - name: the words of the station's name, or "".
//   - searchFlags: the criteria, the sort, and the limit, each criterion "" when not given.
//
// Returns:
//   - *directory.Query: the query.
//   - error: a refusal of an order gofi does not sort by, or of a limit out of range.
func queryOf(name string, searchFlags *radioflags.SearchFlags) (*directory.Query, error) {
	query := &directory.Query{
		Name: strings.TrimSpace(name), Tag: strings.TrimSpace(searchFlags.Tag), Country: "", CountryCode: "",
		Language: strings.TrimSpace(searchFlags.Language), Codec: strings.TrimSpace(searchFlags.Codec), Order: "",
		BitrateMin: 0, Limit: searchFlags.Limit, Offset: 0, Reverse: false,
	}

	switch strings.ToLower(strings.TrimSpace(searchFlags.Order)) {
	case "votes", "":
		query.Order, query.Reverse = directory.OrderVotes, true
	case "clicks":
		query.Order, query.Reverse = directory.OrderClicks, true
	case "name":
		query.Order = directory.OrderName
	default:
		return nil, fmt.Errorf("%w: %q", errBadOrder, searchFlags.Order)
	}

	if searchFlags.Limit < 1 || searchFlags.Limit > maxLimit {
		return nil, fmt.Errorf("%w: %d", errBadLimit, searchFlags.Limit)
	}

	country := strings.TrimSpace(searchFlags.Country)
	if len(country) == countryCodeLength {
		query.CountryCode = strings.ToUpper(country)
	} else {
		query.Country = country
	}

	return query, nil
}

// writeStations writes the table of a search's stations, under a header.
//
// Parameters:
//   - out: where the table goes.
//   - found: the stations.
//
// Returns:
//   - error: the write failure.
func writeStations(out io.Writer, found []directory.Station) error {
	table := output.NewTable(out)
	ids := directory.ShortIDs(found)

	table.Row("NAME", "CODEC", "BITRATE", "COUNTRY", "TAGS", "ID")

	for i := range found {
		station := &found[i]

		codec := station.Codec
		if station.HLS {
			codec = strings.TrimSpace(codec + " HLS")
		}

		bitrate := ""
		if station.Bitrate > 0 {
			bitrate = strconv.Itoa(station.Bitrate) + " kbps"
		}

		tags := strings.Join(station.Tags[:min(len(station.Tags), tagsShown)], ", ")

		table.Row(
			shorten(station.Name, shownName), codec, bitrate, station.CountryCode, shorten(tags, shownTags), ids[i],
		)
	}

	return table.Flush()
}

// shorten cuts text to at most limit characters, ending a cut one with an ellipsis.
//
// Parameters:
//   - text: the text.
//   - limit: the most characters kept.
//
// Returns:
//   - string: the text, shortened.
func shorten(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}

	runes := []rune(text)

	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}
