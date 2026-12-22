// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package directory

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/directorytest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// newFinder returns a finder that searches a fake radio-browser and remembers its searches in a
// file of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Finder: the finder.
//   - *directorytest.Fake: the fake, which lists [directorytest.Stations].
func newFinder(t *testing.T) (Finder, *directorytest.Fake) {
	t.Helper()

	fake := directorytest.New(t, directorytest.Stations())

	memory := filepath.Join(t.TempDir(), "cache", "radio-search.json")

	return Finder{Client: newClient(t, fake.URL()), Memory: memory}, fake
}

// TestFinderSearch covers the request each query sends to the directory:
//   - a top list without criteria, by votes or by clicks.
//   - a search by name without criteria.
//   - a search with criteria.
func TestFinderSearch(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		// query is what the search is asked for.
		query *Query
		// path is what the directory is asked for.
		path string
		// sent is the query sent.
		sent url.Values
	}{
		"most voted": {
			query: &Query{Order: OrderVotes, Limit: 20, Reverse: true}, path: "/json/stations/topvote",
			sent: url.Values{"limit": {"20"}, "hidebroken": {"true"}},
		},
		"most clicked": {
			query: &Query{Order: OrderClicks, Limit: 5, Reverse: true}, path: "/json/stations/topclick",
			sent: url.Values{"limit": {"5"}, "hidebroken": {"true"}},
		},
		"by name": {
			query: &Query{Order: OrderName, Limit: 3}, path: "/json/stations/search",
			sent: url.Values{"order": {"name"}, "limit": {"3"}, "hidebroken": {"true"}},
		},
		"criteria": {
			query: &Query{CountryCode: "FR", Order: OrderVotes, Limit: 20, Reverse: true}, path: "/json/stations/search",
			sent: url.Values{
				"countrycode": {"FR"}, "order": {"votes"}, "reverse": {"true"}, "limit": {"20"}, "hidebroken": {"true"},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			finder, fake := newFinder(t)

			_, err := finder.Search(t.Context(), tc.query)
			require.NoError(t, err)

			requests := fake.Requests()
			require.Len(t, requests, 1)
			assert.Equal(t, tc.path, requests[0].Path)
			assert.Equal(t, tc.sent, requests[0].Query)
			assert.NoFileExists(t, finder.Memory, "a search alone remembers nothing")
		})
	}
}

// TestFinderStation covers naming a station:
//   - by its full ID, without a search.
//   - by the short ID of the last search, once it is remembered.
//   - by an ID no search names.
//   - by an ID the directory does not list.
func TestFinderStation(t *testing.T) {
	t.Parallel()

	finder, _ := newFinder(t)

	station, err := finder.Station(t.Context(), strings.ToUpper(directorytest.FIP))
	require.NoError(t, err)
	assert.Equal(t, "FIP", station.Name)

	_, err = finder.Station(t.Context(), "3b5d7f9a")
	require.ErrorIs(t, err, ErrUnknownID)

	found, err := finder.Search(t.Context(), &Query{CountryCode: "FR", Order: OrderVotes, Limit: 20, Reverse: true})
	require.NoError(t, err)
	require.NoError(t, finder.Remember(found))

	station, err = finder.Station(t.Context(), "3b5d7f9a")
	require.NoError(t, err)
	assert.Equal(t, directorytest.Arte, station.UUID)

	_, err = finder.Station(t.Context(), "00000000-0000-4000-8000-000000000000")
	require.ErrorIs(t, err, errNotFound)
}

// TestResolve covers the IDs a pick takes:
//   - a full UUID in any case, with or without a search.
//   - the start of one from the last search.
//   - the IDs that name no station or several.
func TestResolve(t *testing.T) {
	t.Parallel()

	finder, _ := newFinder(t)

	id, err := finder.resolve(" " + strings.ToUpper(directorytest.FIP) + " ")
	require.NoError(t, err)
	assert.Equal(t, directorytest.FIP, id, "a full id needs no search")

	_, err = finder.resolve("56f6bfc1")
	require.ErrorIs(t, err, ErrUnknownID, "no search is remembered")

	require.NoError(t, finder.Remember([]Station{
		{UUID: directorytest.FIP}, {UUID: directorytest.Paradise}, {UUID: "9a1c3e5f-0000-4000-8000-000000000000"},
	}))

	info, err := os.Stat(finder.Memory)
	require.NoError(t, err)
	dirstest.AssertMode(t, 0o600, info, "the search is the user's own")

	id, err = finder.resolve("56F6BFC1")
	require.NoError(t, err)
	assert.Equal(t, directorytest.FIP, id)

	_, err = finder.resolve("9a1c3e5f")
	require.ErrorIs(t, err, ErrAmbiguousID)

	id, err = finder.resolve("9a1c3e5f-7")
	require.NoError(t, err)
	assert.Equal(t, directorytest.Paradise, id)

	for _, unknown := range []string{"0f2e4d6c", "56f", ""} {
		_, err = finder.resolve(unknown)
		require.ErrorIs(t, err, ErrUnknownID, unknown)
	}
}

// TestResolveUnreadable covers a memory file that does not decode naming no station, and one that
// cannot be read failing.
func TestResolveUnreadable(t *testing.T) {
	t.Parallel()

	garbled := filepath.Join(t.TempDir(), "radio-search.json")
	require.NoError(t, os.WriteFile(garbled, []byte("{not json"), 0o600))

	_, err := Finder{Client: nil, Memory: garbled}.resolve("56f6bfc1")
	require.ErrorIs(t, err, ErrUnknownID)

	_, err = Finder{Client: nil, Memory: t.TempDir()}.Station(t.Context(), "56f6bfc1")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrUnknownID)

	blocked := filepath.Join(garbled, "radio-search.json")
	require.Error(t, Finder{Client: nil, Memory: blocked}.Remember(nil), "the cache directory is a file")
}

// TestShortIDs covers the IDs a search shows. Each is eight characters, or more while two stations
// share their start.
func TestShortIDs(t *testing.T) {
	t.Parallel()

	assert.Empty(t, ShortIDs(nil))
	assert.Equal(t, []string{"56f6bfc1", "9a1c3e5f"}, ShortIDs([]Station{
		{UUID: directorytest.FIP}, {UUID: directorytest.Paradise},
	}))
	assert.Equal(t, []string{"56f6bfc1-0", "56f6bfc1-1"}, ShortIDs([]Station{
		{UUID: directorytest.FIP}, {UUID: "56f6bfc1-1b2c-4c7f-a7b4-1d6b2a0c3e01"},
	}))
	assert.Equal(t, []string{directorytest.FIP, directorytest.FIP}, ShortIDs([]Station{
		{UUID: directorytest.FIP}, {UUID: directorytest.FIP},
	}), "the same station twice shows its whole id")
}

// TestFinderSearchFailure covers the directory failing a search.
func TestFinderSearchFailure(t *testing.T) {
	t.Parallel()

	finder, fake := newFinder(t)
	fake.Fail(http.StatusServiceUnavailable)

	_, err := finder.Search(t.Context(), &Query{Name: "fip", Order: OrderVotes, Limit: 20, Reverse: true})
	require.ErrorIs(t, err, errUnavailable)
}
