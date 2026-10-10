// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
)

// SearchRequest is a station search the user asked for. Each criterion is "" when not given.
type SearchRequest struct {
	// Query matches the station's name.
	Query string
	// Tag matches one of the station's tags.
	Tag string
	// Country is a two-letter country code, such as FR, or a part of a country's name.
	Country string
	// Language matches a language the station speaks.
	Language string
	// Codec matches the stream's codec.
	Codec string
	// Order sorts the stations: votes, clicks or name.
	Order string
	// Limit is the most stations shown.
	Limit int
}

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
	// ErrBadOrder is returned for a sort that is not votes, clicks or name.
	ErrBadOrder = errors.New("stations sort by votes, clicks or name")
	// ErrBadLimit is returned for a limit out of range.
	ErrBadLimit = errors.New("limits must be from 1 to 1000")
)

// Search finds the working stations radio-browser.info lists that match a request, and writes a
// table of them: the name, codec, bitrate, country code, first tags, and a short ID that gofi
// radio add --from-browser takes. A request without criteria lists the stations with the most
// votes, or those started most in the last day when sorted by clicks. The IDs are remembered
// for the next add.
//
// Parameters:
//   - ctx: bounds the requests.
//   - out: where the table goes.
//   - req: the criteria, the sort and the limit.
//
// Returns:
//   - error: [ErrBadOrder], [ErrBadLimit], the directory's failure, or the write failure.
func (f Finder) Search(ctx context.Context, out io.Writer, req *SearchRequest) error {
	query, err := queryOf(req)
	if err != nil {
		return err
	}

	found, err := f.find(ctx, query)
	if err != nil {
		return err
	}

	if len(found) == 0 {
		return write(out, "No stations found.\n")
	}

	err = writeStations(out, found)
	if err != nil {
		return err
	}

	return f.remember(found)
}

// find asks the directory for the stations of a query: a top list when it has no criteria and
// sorts by votes or clicks, or a search.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the query.
//
// Returns:
//   - []browser.Station: the stations.
//   - error: the directory's failure.
func (f Finder) find(ctx context.Context, query *browser.Query) ([]browser.Station, error) {
	criteria := query.Name + query.Tag + query.Country + query.CountryCode + query.Language + query.Codec
	if criteria != "" {
		return f.Directory.Search(ctx, query) //nolint:wrapcheck // The directory's errors say what failed.
	}

	switch query.Order {
	case browser.OrderVotes:
		return f.Directory.TopVoted(ctx, query.Limit) //nolint:wrapcheck // The directory's errors say what failed.
	case browser.OrderClicks:
		return f.Directory.TopClicked(ctx, query.Limit) //nolint:wrapcheck // The directory's errors say what failed.
	default:
		return f.Directory.Search(ctx, query) //nolint:wrapcheck // The directory's errors say what failed.
	}
}

// queryOf turns a request into the directory's query: votes and clicks sort most first, and a
// two-letter country is a country code.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *browser.Query: the query.
//   - error: [ErrBadOrder] or [ErrBadLimit].
func queryOf(req *SearchRequest) (*browser.Query, error) {
	query := &browser.Query{
		Name: strings.TrimSpace(req.Query), Tag: strings.TrimSpace(req.Tag), Country: "", CountryCode: "",
		Language: strings.TrimSpace(req.Language), Codec: strings.TrimSpace(req.Codec), Order: "",
		BitrateMin: 0, Limit: req.Limit, Offset: 0, Reverse: false,
	}

	switch strings.ToLower(strings.TrimSpace(req.Order)) {
	case "votes", "":
		query.Order, query.Reverse = browser.OrderVotes, true
	case "clicks":
		query.Order, query.Reverse = browser.OrderClicks, true
	case "name":
		query.Order = browser.OrderName
	default:
		return nil, fmt.Errorf("%w: %q", ErrBadOrder, req.Order)
	}

	if req.Limit < 1 || req.Limit > maxLimit {
		return nil, fmt.Errorf("%w: %d", ErrBadLimit, req.Limit)
	}

	country := strings.TrimSpace(req.Country)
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
func writeStations(out io.Writer, found []browser.Station) error {
	table := tabwriter.NewWriter(out, 0, 0, columnGap, ' ', 0)
	ids := shortIDs(found)

	_, err := fmt.Fprintln(table, "NAME\tCODEC\tBITRATE\tCOUNTRY\tTAGS\tID")
	if err != nil {
		return fmt.Errorf("write stations: %w", err)
	}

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

		_, err = fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", shorten(station.Name, shownName), codec, bitrate,
			station.CountryCode, shorten(tags, shownTags), ids[i])
		if err != nil {
			return fmt.Errorf("write stations: %w", err)
		}
	}

	err = table.Flush()
	if err != nil {
		return fmt.Errorf("write stations: %w", err)
	}

	return nil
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
