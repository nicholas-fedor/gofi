// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Station is a station radio-browser lists. Its text is safe to show and store. Each detail is
// "", 0 or false when the directory does not say.
type Station struct {
	// UUID identifies the station across radio-browser's servers, in lower case.
	UUID string
	// Name is the station's name.
	Name string
	// URL is the stream URL the station was added with, which may be a playlist.
	URL string
	// ResolvedURL is the stream URL with playlists and redirects followed.
	ResolvedURL string
	// Homepage is the station's web site.
	Homepage string
	// Favicon is the address of the station's icon.
	Favicon string
	// CountryCode is the station's ISO 3166-1 country code in upper case, such as FR.
	CountryCode string
	// Codec is the stream's codec at the directory's last check, such as MP3 or AAC+.
	Codec string
	// Tags lists the station's tags, most telling first, such as jazz and eclectic.
	Tags []string
	// Languages lists the languages the station speaks, such as french.
	Languages []string
	// Bitrate is the stream's bitrate in kbps at the last check.
	Bitrate int
	// Votes counts the votes the station has had.
	Votes int
	// ClickCount counts how often the station was started in the last day.
	ClickCount int
	// HLS reports whether the stream is sent over HLS.
	HLS bool
	// LastCheckOK reports whether the directory's last check reached the stream.
	LastCheckOK bool
}

// Query is a station search. Every criterion left "" or 0 matches every station, and each
// text criterion matches a part of the station's value.
type Query struct {
	// Name matches the station's name.
	Name string
	// Tag matches one of the station's tags.
	Tag string
	// Country matches the station's country by its name, such as France.
	Country string
	// CountryCode is the station's two-letter country code, such as FR.
	CountryCode string
	// Language matches one of the languages the station speaks, such as french.
	Language string
	// Codec matches the stream's codec, such as MP3.
	Codec string
	// Order sorts the stations, or is "" for by name.
	Order Order
	// BitrateMin is the lowest bitrate in kbps, or 0 for any.
	BitrateMin int
	// Limit is the most stations returned, or 0 for the directory's own limit.
	Limit int
	// Offset skips that many stations, for paging.
	Offset int
	// Reverse sorts the stations the other way, such as most votes first.
	Reverse bool
}

// Order sorts the stations of a search, as radio-browser names the sort.
type Order string

// Sorts of a search.
const (
	// OrderName sorts by name.
	OrderName Order = "name"
	// OrderVotes sorts by the votes a station has had.
	OrderVotes Order = "votes"
	// OrderClicks sorts by how often a station was started in the last day.
	OrderClicks Order = "clickcount"
)

// idShape is the layout of a station's UUID, such as 9617a958-0601-11e8-ae97-52543be04c81, with
// an x for each hex digit.
const idShape = "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"

var (
	// errNotFound is returned for a station UUID radio-browser does not list.
	errNotFound = errors.New("radio-browser lists no station with that id")
	// errBadID is returned for a station ID that is not a UUID.
	errBadID = errors.New("station ids are UUIDs, such as 9617a958-0601-11e8-ae97-52543be04c81")
)

// StreamURL returns the address to play: the resolved stream URL, which needs no playlist read,
// or the URL the station was added with when the directory has not resolved it.
//
// Returns:
//   - string: the stream URL, or "" when the directory gives none.
func (s *Station) StreamURL() string {
	if s.ResolvedURL != "" {
		return s.ResolvedURL
	}

	return s.URL
}

// Search returns the working stations that match query.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the criteria, sort and page.
//
// Returns:
//   - []Station: the stations, in the query's order.
//   - error: the request failure, as [Client] describes it.
func (c *Client) Search(ctx context.Context, query *Query) ([]Station, error) {
	values := url.Values{"hidebroken": {trueText}}

	for key, value := range map[string]string{
		"name": query.Name, "tag": query.Tag, "country": query.Country, "countrycode": query.CountryCode,
		"language": query.Language, "codec": query.Codec, "order": string(query.Order),
	} {
		if value = strings.TrimSpace(value); value != "" {
			values.Set(key, value)
		}
	}

	for key, value := range map[string]int{
		"bitrateMin": query.BitrateMin, "limit": query.Limit, "offset": query.Offset,
	} {
		if value > 0 {
			values.Set(key, strconv.Itoa(value))
		}
	}

	if query.Reverse {
		values.Set("reverse", trueText)
	}

	return c.stations(ctx, "/json/stations/search", values)
}

// topClicked returns the working stations started most often in the last day, most first.
//
// Parameters:
//   - ctx: bounds the requests.
//   - limit: the most stations returned, or 0 for the directory's own limit.
//
// Returns:
//   - []Station: the stations.
//   - error: the request failure, as [Client] describes it.
func (c *Client) topClicked(ctx context.Context, limit int) ([]Station, error) {
	return c.stations(ctx, "/json/stations/topclick", topQuery(limit))
}

// topVoted returns the working stations with the most votes, most first.
//
// Parameters:
//   - ctx: bounds the requests.
//   - limit: the most stations returned, or 0 for the directory's own limit.
//
// Returns:
//   - []Station: the stations.
//   - error: the request failure, as [Client] describes it.
func (c *Client) topVoted(ctx context.Context, limit int) ([]Station, error) {
	return c.stations(ctx, "/json/stations/topvote", topQuery(limit))
}

// station returns the station with a UUID.
//
// Parameters:
//   - ctx: bounds the requests.
//   - id: the station's UUID, in any case.
//
// Returns:
//   - station: the station.
//   - error: a refusal of an ID that is not a UUID, a failure for an ID the directory does not
//     list, or the request failure, as [Client] describes it.
func (c *Client) station(ctx context.Context, id string) (Station, error) {
	uuid, ok := normalID(id)
	if !ok {
		return Station{}, fmt.Errorf("%w: %q", errBadID, id)
	}

	found, err := c.stations(ctx, "/json/stations/byuuid", url.Values{"uuids": {uuid}})
	if err != nil {
		return Station{}, err
	}

	for i := range found {
		if found[i].UUID == uuid {
			return found[i], nil
		}
	}

	return Station{}, fmt.Errorf("%w: %s", errNotFound, uuid)
}

// Click tells radio-browser that the user started the station with a UUID, as the directory
// asks of every client, so popular stations rank higher. The directory counts one click per
// station and address a day.
//
// Parameters:
//   - ctx: bounds the requests.
//   - id: the station's UUID, in any case.
//
// Returns:
//   - error: a refusal of an ID that is not a UUID, or the request failure, as [Client] describes it.
func (c *Client) Click(ctx context.Context, id string) error {
	uuid, ok := normalID(id)
	if !ok {
		return fmt.Errorf("%w: %q", errBadID, id)
	}

	err := c.getJSON(ctx, "/json/url/"+uuid, nil, nil)
	if err != nil {
		return fmt.Errorf("count the play: %w", err)
	}

	return nil
}

// stations asks for a list of stations.
//
// Parameters:
//   - ctx: bounds the requests.
//   - path: the list's path.
//   - query: the query.
//
// Returns:
//   - []Station: the stations with a valid UUID, in the server's order.
//   - error: the request failure.
func (c *Client) stations(ctx context.Context, path string, query url.Values) ([]Station, error) {
	var wire []wireStation

	err := c.getJSON(ctx, path, query, &wire)
	if err != nil {
		return nil, fmt.Errorf("find stations: %w", err)
	}

	return stationsOf(wire), nil
}

// ValidID reports whether id is a station's UUID, in any case.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - bool: whether id is a UUID.
func ValidID(id string) bool {
	_, ok := normalID(id)

	return ok
}

// normalID checks a station's UUID and puts it in lower case.
//
// Parameters:
//   - id: the ID, in any case, perhaps with spaces around it.
//
// Returns:
//   - string: the UUID in lower case.
//   - bool: whether id is a UUID.
func normalID(id string) (string, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if len(id) != len(idShape) {
		return "", false
	}

	for i := range len(id) {
		hex := (id[i] >= '0' && id[i] <= '9') || (id[i] >= 'a' && id[i] <= 'f')
		if (idShape[i] == '-') != (id[i] == '-') || (idShape[i] != '-' && !hex) {
			return "", false
		}
	}

	return id, true
}

// topQuery returns the query of a top list.
//
// Parameters:
//   - limit: the most stations returned, or 0 for the directory's own limit.
//
// Returns:
//   - [url.Values]: the query, which leaves out broken stations.
func topQuery(limit int) url.Values {
	values := url.Values{"hidebroken": {trueText}}
	if limit > 0 {
		values.Set("limit", strconv.Itoa(limit))
	}

	return values
}
