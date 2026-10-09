// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestSearchCounts covers the panel title's counts: matches only from finished sources, a
// source counting as finished once it answered, timed out or failed, sources out of search
// left out, and the singular words.
func TestSearchCounts(t *testing.T) {
	t.Parallel()

	group := func(name string, status searchStatus, found sources.Results) searchGroup {
		return searchGroup{source: search.Participant{Key: name, Name: name}, results: found, status: status}
	}

	one := sources.Results{Tracks: []sources.Track{{Title: "Roygbiv"}}}
	many := sources.Results{Tracks: make([]sources.Track, 1284)}

	// tests lists each set of groups and the counts they give.
	tests := []struct {
		// name names the case.
		name string
		// groups are the groups of the search.
		groups []searchGroup
		// want is the counts.
		want string
	}{
		{name: "no query", groups: nil, want: ""},
		{
			name: "board",
			groups: []searchGroup{
				group("Local", searchDone, boardResults()),
				group("Jellyfin", searchFailed, sources.Results{}),
				group("Navidrome", searchSearching, sources.Results{}),
				group("Plex", searchOut, sources.Results{}),
			},
			want: "43 results · 2 of 3 sources",
		},
		{
			name: "timed out counts as finished",
			groups: []searchGroup{
				group("Local", searchDone, one), group("Navidrome", searchTimedOut, sources.Results{}),
			},
			want: "1 result · 2 of 2 sources",
		},
		{
			name:   "single source",
			groups: []searchGroup{group("Navidrome", searchSearching, sources.Results{})},
			want:   "0 results · 0 of 1 source",
		},
		{
			name:   "thousands",
			groups: []searchGroup{group("Local", searchDone, many)},
			want:   "1,284 results · 1 of 1 source",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newSearchState(t.Context(), nil)
			s.groups = tt.groups

			assert.Equal(t, tt.want, s.counts())
		})
	}
}

// TestSearchFormats covers the small formatters of the results: answer times, album counts,
// joined details and track lengths.
func TestSearchFormats(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "0 ms", tookText(400*time.Microsecond))
	assert.Equal(t, "18 ms", tookText(18*time.Millisecond))
	assert.Equal(t, "999 ms", tookText(999*time.Millisecond))
	assert.Equal(t, "1.3 s", tookText(1300*time.Millisecond))

	assert.Empty(t, albumCount(0))
	assert.Equal(t, "1 album", albumCount(1))
	assert.Equal(t, "1,284 albums", albumCount(1284))

	assert.Equal(t, "Boards of Canada · 1998", joinDetails("Boards of Canada", "1998"))
	assert.Equal(t, "1998", joinDetails("", "1998"))
	assert.Equal(t, "Air", joinDetails("Air", ""))
	assert.Empty(t, joinDetails())

	assert.Empty(t, trackLength(0))
	assert.Equal(t, "2:31", trackLength(mmss(2, 31)))
	assert.Equal(t, "1:02:03", trackLength(time.Hour+mmss(2, 3)))
}
