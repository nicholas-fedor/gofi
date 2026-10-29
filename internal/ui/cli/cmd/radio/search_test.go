// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory/directorytest"
	radioflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
)

// searchDefaults returns the search flags of gofi radio search when none is given.
//
// Returns:
//   - *radioflags.SearchFlags: the flags, most voted first and twenty stations at most.
func searchDefaults() *radioflags.SearchFlags {
	return &radioflags.SearchFlags{Tag: "", Country: "", Language: "", Codec: "", Order: "votes", Limit: 20}
}

// TestSearchStations covers the table of a search. It has a header, then each station's name,
// codec, bitrate, country, first tags and short ID. HLS is marked, and the IDs are remembered for a
// pick.
func TestSearchStations(t *testing.T) {
	t.Parallel()

	finder, fake := fakeFinder(t)

	var out bytes.Buffer

	flags := searchDefaults()
	flags.Country = "fr"

	require.NoError(t, searchStations(t.Context(), &out, finder, "", flags))

	row := "%-12s%-9s%-10s%-9s%-23s%s\n"
	assert.Equal(t, fmt.Sprintf(row, "NAME", "CODEC", "BITRATE", "COUNTRY", "TAGS", "ID")+
		fmt.Sprintf(row, "FIP", "AAC", "192 kbps", "FR", "jazz, eclectic, world", "56f6bfc1")+
		fmt.Sprintf(row, "Arte Radio", "AAC HLS", "64 kbps", "FR", "talk", "3b5d7f9a"), out.String())

	assert.Equal(t, url.Values{
		"countrycode": {"FR"}, "order": {"votes"}, "reverse": {"true"}, "limit": {"20"}, "hidebroken": {"true"},
	}, fake.Requests()[0].Query, "a two-letter country is a code, and votes sort most first")

	station, err := finder.Station(t.Context(), "3b5d7f9a")
	require.NoError(t, err)
	assert.Equal(t, directorytest.Arte, station.UUID, "the search is remembered")
}

// TestSearchCriteria covers what each search asks the directory:
//   - a top list without criteria, by votes or by clicks.
//   - the stations by name without criteria.
//   - a country's name.
//   - the filters and the name together.
func TestSearchCriteria(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// name is the words of the station's name.
		name string
		// flags are the search flags.
		flags *radioflags.SearchFlags
		// path is what the directory is asked for.
		path string
		// query is the query sent.
		query url.Values
	}{
		"most voted": {
			flags: searchDefaults(), path: "/json/stations/topvote",
			query: url.Values{"limit": {"20"}, "hidebroken": {"true"}},
		},
		"most clicked": {
			flags: &radioflags.SearchFlags{Order: "Clicks", Limit: 5},
			path:  "/json/stations/topclick", query: url.Values{"limit": {"5"}, "hidebroken": {"true"}},
		},
		"by name": {
			flags: &radioflags.SearchFlags{Order: "name", Limit: 3},
			path:  "/json/stations/search", query: url.Values{"order": {"name"}, "limit": {"3"}, "hidebroken": {"true"}},
		},
		"filters": {
			name: " groove  salad ",
			flags: &radioflags.SearchFlags{
				Tag: "ambient", Country: "United States", Language: "english", Codec: "MP3", Order: "clicks", Limit: 10,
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

			finder, fake := fakeFinder(t)

			require.NoError(t, searchStations(t.Context(), &bytes.Buffer{}, finder, tc.name, tc.flags))

			requests := fake.Requests()
			require.Len(t, requests, 1)
			assert.Equal(t, tc.path, requests[0].Path)
			assert.Equal(t, tc.query, requests[0].Query)
		})
	}
}

// TestSearchRefusals covers a sort and limits the search does not take, which ask the directory
// nothing. It also covers a search that finds nothing, and the directory failing.
func TestSearchRefusals(t *testing.T) {
	t.Parallel()

	finder, fake := fakeFinder(t)

	var out bytes.Buffer

	search := func(name string, flags *radioflags.SearchFlags) error {
		return searchStations(t.Context(), &out, finder, name, flags)
	}

	require.ErrorIs(t, search("", &radioflags.SearchFlags{Order: "random", Limit: 5}), ErrBadOrder)
	require.ErrorIs(t, search("", &radioflags.SearchFlags{Order: "votes", Limit: 0}), ErrBadLimit)
	require.ErrorIs(t, search("", &radioflags.SearchFlags{Order: "votes", Limit: 1001}), ErrBadLimit)
	assert.Empty(t, fake.Requests(), "a refused search asks nothing")

	require.NoError(t, search("no such station", searchDefaults()))
	assert.Equal(t, "No stations found.\n", out.String())

	fake.Fail(http.StatusServiceUnavailable)

	require.ErrorIs(t, search("fip", searchDefaults()), directory.ErrUnavailable)
}

// TestShorten covers long names and tags ending in an ellipsis within their column.
func TestShorten(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "FIP", shorten("FIP", 5))
	assert.Equal(t, "Radio…", shorten("Radio Paradise", 7))
	assert.Equal(t, strings.Repeat("é", 4)+"…", shorten(strings.Repeat("é", 9), 5))
}
