// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// artistIndex is the getArtists result, which groups every artist under an index letter.
type artistIndex struct {
	// Index lists the groups in the server's order.
	Index []artistGroup `json:"index"`
}

// artistGroup is one index letter of the getArtists result.
type artistGroup struct {
	// Artist lists the group's artists in the server's order.
	Artist []Artist `json:"artist"`
}

// The getAlbumList2 lists, one for each album order, and the years that bound the byYear list.
const (
	// listNewest is the list that starts with the most recently added album.
	listNewest = "newest"
	// listByName is the list of albums by title.
	listByName = "alphabeticalByName"
	// listByArtist is the list of albums by album artist, and each artist's albums by title.
	listByArtist = "alphabeticalByArtist"
	// listByYear is the list of the albums released from fromYear to toYear, oldest first when
	// fromYear is the lower. Servers refuse it without both years.
	listByYear = "byYear"
	// listFrequent is the list that starts with the most played album. Navidrome leaves out the
	// albums never played.
	listFrequent = "frequent"
	// listRandom is a random list, shuffled again on every call.
	listRandom = "random"
	// firstYear is the fromYear of the byYear list. It is 0 so that albums without a year are
	// listed too, first. Servers give such albums year 0.
	firstYear = "0"
	// lastYear is the toYear of the byYear list, a year after every album's.
	lastYear = "9999"
	// typeParam is the getAlbumList2 parameter that names the list.
	typeParam = "type"
)

// matchAll is the search3 query that matches everything. OpenSubsonic servers must answer an
// empty query with the whole library, and the spec spells it as two double quotes. Navidrome
// and gonic both recognize that form, and Navidrome releases such as 0.55 recognize no other.
const matchAll = `""`

// listParams returns the getAlbumList2 parameters that select the list in an order.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - [url.Values]: the list type, and the years of the byYear list.
//   - error: [catalog.ErrUnsupportedSort] for a value that names no order.
func listParams(sort catalog.AlbumSort) (url.Values, error) {
	switch sort {
	case catalog.SortAdded:
		return url.Values{typeParam: {listNewest}}, nil
	case catalog.SortName:
		return url.Values{typeParam: {listByName}}, nil
	case catalog.SortArtist:
		return url.Values{typeParam: {listByArtist}}, nil
	case catalog.SortYear:
		return url.Values{typeParam: {listByYear}, "fromYear": {firstYear}, "toYear": {lastYear}}, nil
	case catalog.SortPlays:
		return url.Values{typeParam: {listFrequent}}, nil
	case catalog.SortRandom:
		return url.Values{typeParam: {listRandom}}, nil
	default:
		return nil, fmt.Errorf("getAlbumList2: %w: %s", catalog.ErrUnsupportedSort, sort)
	}
}

// Artists returns every artist on the server through one getArtists call, with the server's
// index groups joined into one list.
//
// The list keeps the server's order, which is by name with leading articles such as The
// ignored. So The Beatles sorts under B. Sorting it again by the raw name would undo that. The
// whole index arrives in one response, bounded like every other response. So even a library of
// tens of thousands of artists takes a single request.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - []Artist: the artists in the server's name order, or nil when the server has none.
//   - error: [errBadResponse] for an answer without the artist index, or the call failure.
func (c *Client) Artists(ctx context.Context) ([]Artist, error) {
	resp, err := c.call(ctx, "getArtists", nil)
	if err != nil {
		return nil, err
	}

	if resp.Artists == nil {
		return nil, fmt.Errorf("getArtists: %w", errBadResponse)
	}

	return flatten(resp.Artists.Index), nil
}

// flatten joins the index groups into one list with a single allocation. The list is in group
// order and then in the order within each group.
//
// Parameters:
//   - groups: the index groups.
//
// Returns:
//   - []Artist: every artist of every group, or nil when the groups hold none.
func flatten(groups []artistGroup) []Artist {
	total := 0

	for _, group := range groups {
		total += len(group.Artist)
	}

	if total == 0 {
		return nil
	}

	artists := make([]Artist, 0, total)

	for _, group := range groups {
		artists = append(artists, group.Artist...)
	}

	return artists
}

// Songs returns one page of every song on the server, through a search3 call with the empty
// query that OpenSubsonic servers answer with the whole library.
//
// The server lists the songs in its natural order, such as the order it scanned them in. It
// does not list them by artist. The Subsonic API has no song listing that sorts by artist and
// pages, so the server's own order is the best one call can give.
//
// Parameters:
//   - ctx: bounds the call.
//   - offset: how many songs to skip, where below 0 counts as 0.
//   - count: the page size, clamped to 1 through 500. A caller that wants more pages on with
//     offset.
//
// Returns:
//   - []Song: the page, shorter than the clamped count at the end of the library, and nil past
//     it.
//   - error: the call failure.
func (c *Client) Songs(ctx context.Context, offset, count int) ([]Song, error) {
	limit := min(max(count, 1), maxPage)

	// The artist and album counts are sent as 0, because search3 reads a missing count as 20.
	params := url.Values{
		"query":       {matchAll},
		"artistCount": {"0"},
		"albumCount":  {"0"},
		"songCount":   {strconv.Itoa(limit)},
		"songOffset":  {strconv.Itoa(max(offset, 0))},
	}

	resp, err := c.call(ctx, "search3", params)
	if err != nil {
		return nil, err
	}

	if resp.SearchResult3 == nil {
		return nil, nil
	}

	return head(resp.SearchResult3.Song, limit), nil
}
