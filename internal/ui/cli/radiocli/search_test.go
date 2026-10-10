// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser/browsertest"
)

// request returns a search request for query with the defaults of gofi radio search.
//
// Parameters:
//   - query: the words of the name.
//
// Returns:
//   - *SearchRequest: the request, most voted first and twenty stations at most.
func request(query string) *SearchRequest {
	return &SearchRequest{Query: query, Tag: "", Country: "", Language: "", Codec: "", Order: "votes", Limit: 20}
}

// TestSearch covers the table of a search: a header, each station's name, codec, bitrate,
// country, first tags and short ID, HLS marked, and the IDs remembered for a pick.
func TestSearch(t *testing.T) {
	t.Parallel()

	finder, fake := newFinder(t)

	var out bytes.Buffer

	req := request("")
	req.Country = "fr"

	require.NoError(t, finder.Search(t.Context(), &out, req))

	row := "%-12s%-9s%-10s%-9s%-23s%s\n"
	assert.Equal(t, fmt.Sprintf(row, "NAME", "CODEC", "BITRATE", "COUNTRY", "TAGS", "ID")+
		fmt.Sprintf(row, "FIP", "AAC", "192 kbps", "FR", "jazz, eclectic, world", "56f6bfc1")+
		fmt.Sprintf(row, "Arte Radio", "AAC HLS", "64 kbps", "FR", "talk", "3b5d7f9a"), out.String())

	assert.Equal(t, url.Values{
		"countrycode": {"FR"}, "order": {"votes"}, "reverse": {"true"}, "limit": {"20"}, "hidebroken": {"true"},
	}, fake.Requests()[0].Query, "a two-letter country is a code, and votes sort most first")

	id, err := finder.resolve("3b5d7f9a")
	require.NoError(t, err)
	assert.Equal(t, browsertest.Arte, id, "the search is remembered")
}

// TestSearchCriteria covers what each request asks the directory: a top list without criteria,
// by votes or by clicks, the stations by name without criteria, a country's name, and the
// filters and the name together.
func TestSearchCriteria(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// req is the request.
		req *SearchRequest
		// path is what the directory is asked for.
		path string
		// query is the query sent.
		query url.Values
	}{
		"most voted": {
			req: request(""), path: "/json/stations/topvote",
			query: url.Values{"limit": {"20"}, "hidebroken": {"true"}},
		},
		"most clicked": {
			req:  &SearchRequest{Order: "Clicks", Limit: 5},
			path: "/json/stations/topclick", query: url.Values{"limit": {"5"}, "hidebroken": {"true"}},
		},
		"by name": {
			req:  &SearchRequest{Order: "name", Limit: 3},
			path: "/json/stations/search", query: url.Values{"order": {"name"}, "limit": {"3"}, "hidebroken": {"true"}},
		},
		"filters": {
			req: &SearchRequest{
				Query: " groove  salad ", Tag: "ambient", Country: "United States", Language: "english", Codec: "MP3",
				Order: "clicks", Limit: 10,
			},
			path: "/json/stations/search",
			query: url.Values{
				"name": {"groove  salad"}, "tag": {"ambient"}, "country": {"United States"}, "language": {"english"},
				"codec": {"MP3"}, "order": {"clickcount"}, "reverse": {"true"}, "limit": {"10"},
				"hidebroken": {"true"},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			finder, fake := newFinder(t)

			require.NoError(t, finder.Search(t.Context(), &bytes.Buffer{}, tc.req))

			requests := fake.Requests()
			require.Len(t, requests, 1)
			assert.Equal(t, tc.path, requests[0].Path)
			assert.Equal(t, tc.query, requests[0].Query)
		})
	}
}

// TestSearchRefusals covers a sort and limits the search does not take, which ask the directory
// nothing, a search that finds nothing, and the directory failing.
func TestSearchRefusals(t *testing.T) {
	t.Parallel()

	finder, fake := newFinder(t)

	var out bytes.Buffer

	require.ErrorIs(t, finder.Search(t.Context(), &out, &SearchRequest{Order: "random", Limit: 5}), ErrBadOrder)
	require.ErrorIs(t, finder.Search(t.Context(), &out, &SearchRequest{Order: "votes", Limit: 0}), ErrBadLimit)
	require.ErrorIs(t, finder.Search(t.Context(), &out, &SearchRequest{Order: "votes", Limit: 1001}), ErrBadLimit)
	assert.Empty(t, fake.Requests(), "a refused search asks nothing")

	require.NoError(t, finder.Search(t.Context(), &out, request("no such station")))
	assert.Equal(t, "No stations found.\n", out.String())

	fake.Fail(http.StatusServiceUnavailable)

	err := finder.Search(t.Context(), &out, request("fip"))
	require.ErrorIs(t, err, browser.ErrUnavailable)
}

// TestShorten covers long names and tags ending in an ellipsis within their column.
func TestShorten(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "FIP", shorten("FIP", 5))
	assert.Equal(t, "Radio…", shorten("Radio Paradise", 7))
	assert.Equal(t, strings.Repeat("é", 4)+"…", shorten(strings.Repeat("é", 9), 5))
}
