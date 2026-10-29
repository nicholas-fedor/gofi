// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"net/url"
	"strconv"
)

// matchAll is the search3 query that matches everything. OpenSubsonic servers must answer an
// empty query with the whole library, and the spec spells it as two double quotes. Navidrome
// and gonic both recognize that form, and Navidrome releases such as 0.55 recognize no other.
const matchAll = `""`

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
