// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// Keys and refs of the SoundCloud tracks the tests find.
const (
	// soundcloudKey is the key of the SoundCloud source.
	soundcloudKey = accounts.SoundCloudKey
	// previewRef is the track SoundCloud serves as a preview alone.
	previewRef = "soundcloud:tracks:902"
	// playsRef is a track SoundCloud plays in full.
	playsRef = "soundcloud:tracks:1"
)

// previewGone reports the preview as held back and every other track as playing in full.
func previewGone(_, ref string) catalog.Availability {
	if ref == previewRef {
		return catalog.PreviewOnly
	}

	return catalog.Available
}

// heldState returns a search of SoundCloud that found the preview and then a track that plays.
// The tracks are checked with gone, and the player and its calls are those rt gives.
func heldState(t *testing.T, gone func(key, ref string) catalog.Availability, rt *view.Runtime) *State {
	t.Helper()

	found := catalog.Results{Tracks: []catalog.Track{
		{Source: soundcloudKey, Ref: previewRef, Title: "Teaser"},
		{Source: soundcloudKey, Ref: playsRef, Title: "Night Drive"},
	}}

	if rt == nil {
		rt = &view.Runtime{}
	}

	rt.Gone = gone
	s := newStateWith(t, []search.Participant{{
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, found, nil)}, Key: soundcloudKey,
		Name: "SoundCloud", InSearch: true,
	}}, rt)
	s.Resize(panelOf(30))
	require.NotNil(t, s.setQuery("night"))
	s.tick(tickMsg{gen: s.gen})
	s.answer(&answerMsg{key: soundcloudKey, answer: search.Answer{Results: found}, gen: s.gen})

	return s
}

// TestSearchCursorSkipsHeldBack covers where the cursor starts. It starts on the first row that
// plays in full, past a first track SoundCloud serves as a preview alone. It starts on the first
// row when no row plays.
func TestSearchCursorSkipsHeldBack(t *testing.T) {
	t.Parallel()

	s := heldState(t, previewGone, nil)

	track, ok := s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Night Drive", track.Title, "the cursor starts past the preview")

	s.rt.Gone = func(string, string) catalog.Availability { return catalog.Unavailable }

	track, ok = s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Teaser", track.Title, "with no row that plays, the cursor starts on the first")
}

// TestSearchEnterHeldBack covers enter and a on a search's track the source serves as a preview
// alone. Neither plays nor queues it, as on an unavailable one. On a track that plays, they do.
func TestSearchEnterHeldBack(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	s := heldState(t, previewGone, &view.Runtime{Player: ctrl, Call: callNow(t)})
	s.cursor = rowKey{key: soundcloudKey, kind: kindTrack, index: 0}

	assert.Nil(t, s.enter(), "enter on a preview plays nothing")
	assert.Nil(t, s.add(), "a on a preview queues nothing")

	s.cursor.index = 1
	assert.Nil(t, run(t, s.enter()), "enter on a track that plays plays it")
}

// TestHeldBackText covers what a track's row shows at its right: its length alone for a track
// that plays, unavailable in place of the length for a video, and the length beside why for any
// other source's track.
func TestHeldBackText(t *testing.T) {
	t.Parallel()

	track := catalog.Track{Source: soundcloudKey, Ref: previewRef, Duration: designtest.MinSec(5, 29)}

	length, label, held := heldBackText(&track, catalog.Available)
	assert.Equal(t, "5:29", length)
	assert.Empty(t, label)
	assert.False(t, held)

	length, label, held = heldBackText(&track, catalog.PreviewOnly)
	assert.Equal(t, "5:29", length)
	assert.Equal(t, catalog.PreviewOnly.String(), label)
	assert.True(t, held)

	video := catalog.Track{Source: accounts.YouTubeKey, Ref: "v1", Duration: designtest.MinSec(5, 29)}

	length, label, held = heldBackText(&video, catalog.Unavailable)
	assert.Equal(t, table.Unavailable, length)
	assert.Empty(t, label)
	assert.True(t, held)
}

// TestSearchCounts covers the panel title's counts. Matches count only from finished sources. A
// source counts as finished once it answered, timed out or failed. Sources out of search are left
// out. The counts also use the singular words.
func TestSearchCounts(t *testing.T) {
	t.Parallel()

	group := func(name string, status groupStatus, found catalog.Results) sourceGroup {
		return sourceGroup{source: search.Participant{Key: name, Name: name}, results: found, status: status}
	}

	one := catalog.Results{Tracks: []catalog.Track{{Title: "Roygbiv"}}}
	many := catalog.Results{Tracks: make([]catalog.Track, 1284)}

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
				group("Local", statusDone, library.SearchResults()),
				group("Jellyfin", statusFailed, catalog.Results{}),
				group("Navidrome", statusSearching, catalog.Results{}),
				group("Plex", statusOut, catalog.Results{}),
			},
			want: "43 results · 2 of 3 sources",
		},
		{
			name: "timed out counts as finished",
			groups: []sourceGroup{
				group("Local", statusDone, one), group("Navidrome", statusTimedOut, catalog.Results{}),
			},
			want: "1 result · 2 of 2 sources",
		},
		{
			name:   "single source",
			groups: []sourceGroup{group("Navidrome", statusSearching, catalog.Results{})},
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

// TestNothingFound covers when a search counts as having found nothing. It does once every source
// it asked has finished and one of them answered. It never does while a source searches, once any
// answer holds a match, or before a query.
func TestNothingFound(t *testing.T) {
	t.Parallel()

	answered := sourceGroup{err: nil, results: catalog.Results{}, took: time.Millisecond, status: statusDone}
	found := answered
	found.results = library.SearchResults()
	waiting := sourceGroup{status: statusSearching}
	failed := sourceGroup{err: library.ErrHTTP500, status: statusFailed}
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

	found := library.YouTubeSearchResults()
	assert.Equal(t, 20, resultCount(&found))

	video := catalog.Track{Title: "Teardrop", Artist: "Massive Attack - Topic", Album: "Mezzanine"}
	youtube := sourceGroup{source: search.Participant{Key: accounts.YouTubeKey, Name: "YouTube"}}
	navidrome := sourceGroup{source: search.Participant{Key: "subsonic:1", Name: "Navidrome"}}

	assert.Equal(t, "Massive Attack - Topic", trackDetail(&youtube, &video), "a video shows its channel")
	assert.Equal(t, "Mezzanine", trackDetail(&navidrome, &video))

	soundcloud := sourceGroup{source: search.Participant{Key: accounts.SoundCloudKey, Name: "SoundCloud"}}
	assert.Equal(t, "Massive Attack - Topic", trackDetail(&soundcloud, &video), "a SoundCloud track shows its uploader")
}
