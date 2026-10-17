// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestSearchCounts covers the panel title's counts: matches only from finished sources, a
// source counting as finished once it answered, timed out or failed, sources out of search
// left out, and the singular words.
func TestSearchCounts(t *testing.T) {
	t.Parallel()

	group := func(name string, status groupStatus, found sources.Results) sourceGroup {
		return sourceGroup{source: search.Participant{Key: name, Name: name}, results: found, status: status}
	}

	one := sources.Results{Tracks: []sources.Track{{Title: "Roygbiv"}}}
	many := sources.Results{Tracks: make([]sources.Track, 1284)}

	// tests lists each set of groups and the counts they give.
	tests := []struct {
		// name names the case.
		name string
		// groups are the groups of the search.
		groups []sourceGroup
		// want is the counts.
		want string
	}{
		{name: "no query", groups: nil, want: ""},
		{
			name: "board",
			groups: []sourceGroup{
				group("Local", statusDone, designtest.SearchResults()),
				group("Jellyfin", statusFailed, sources.Results{}),
				group("Navidrome", statusSearching, sources.Results{}),
				group("Plex", statusOut, sources.Results{}),
			},
			want: "43 results · 2 of 3 sources",
		},
		{
			name: "timed out counts as finished",
			groups: []sourceGroup{
				group("Local", statusDone, one), group("Navidrome", statusTimedOut, sources.Results{}),
			},
			want: "1 result · 2 of 2 sources",
		},
		{
			name:   "single source",
			groups: []sourceGroup{group("Navidrome", statusSearching, sources.Results{})},
			want:   "0 results · 0 of 1 source",
		},
		{
			name:   "thousands",
			groups: []sourceGroup{group("Local", statusDone, many)},
			want:   "1,284 results · 1 of 1 source",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newState(t, nil)
			s.groups = tt.groups

			assert.Equal(t, tt.want, s.counts())
		})
	}
}

// TestNothingFound covers when a search counts as having found nothing: once every source it
// asked has finished and one of them answered, and never while a source searches, once any
// answer holds a match, or before a query.
func TestNothingFound(t *testing.T) {
	t.Parallel()

	answered := sourceGroup{err: nil, results: sources.Results{}, took: time.Millisecond, status: statusDone}
	found := answered
	found.results = designtest.SearchResults()
	waiting := sourceGroup{status: statusSearching}
	failed := sourceGroup{err: designtest.ErrHTTP500, status: statusFailed}
	out := sourceGroup{status: statusOut}

	// tests lists each set of groups and whether it found nothing.
	tests := []struct {
		// name names the case.
		name string
		// groups are the search's groups.
		groups []sourceGroup
		// want is whether the search found nothing.
		want bool
	}{
		{name: "no query", groups: nil, want: false},
		{name: "every source answered", groups: []sourceGroup{answered, failed, out}, want: true},
		{name: "a source searches", groups: []sourceGroup{answered, waiting}, want: false},
		{name: "an answer holds a match", groups: []sourceGroup{answered, found}, want: false},
		{name: "no source answered", groups: []sourceGroup{failed, out}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := State{groups: tt.groups}
			assert.Equal(t, tt.want, s.nothingFound())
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
}

// TestSearchVideoText covers what a search counts and shows of a source whose tracks are videos:
// its playlists count among its results, and a video shows its channel where another source's
// track shows its album.
func TestSearchVideoText(t *testing.T) {
	t.Parallel()

	found := designtest.YouTubeSearchResults()
	assert.Equal(t, 20, resultCount(&found))

	video := sources.Track{Title: "Teardrop", Artist: "Massive Attack - Topic", Album: "Mezzanine"}
	youtube := sourceGroup{source: search.Participant{Key: designtest.YouTubeKey, Name: "YouTube"}}
	navidrome := sourceGroup{source: search.Participant{Key: "navidrome:1", Name: "Navidrome"}}

	assert.Equal(t, "Massive Attack - Topic", trackDetail(&youtube, &video), "a video shows its channel")
	assert.Equal(t, "Mezzanine", trackDetail(&navidrome, &video))

	soundcloud := sourceGroup{source: search.Participant{Key: designtest.SoundCloudKey, Name: "SoundCloud"}}
	assert.Equal(t, "Massive Attack - Topic", trackDetail(&soundcloud, &video), "a SoundCloud track shows its uploader")
}
