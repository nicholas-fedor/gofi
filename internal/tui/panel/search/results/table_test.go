// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package results

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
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

var (
	// drivers declares the kinds of source the drivers declare.
	drivers = &accounts.Accounts{}
	// clipKinds declares two kinds no driver declares. The "clips" kind plays videos, which its
	// users post. The "youtube" kind declares neither, for the tests to show that a kind's
	// declaration decides and not its name.
	clipKinds = accounts.Declared{
		"clips":   {Name: "clips", PlaysVideos: true, UserPosted: true},
		"youtube": {Name: "youtube"},
	}
)

// previewGone reports the preview as held back and every other track as playing in full.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - catalog.Availability: how much of it plays.
func previewGone(track *catalog.Track) catalog.Availability {
	if track.Ref == previewRef {
		return catalog.PreviewOnly
	}

	return catalog.Available
}

// heldState returns the results of a search of SoundCloud that found the preview and then a track
// that plays, with the preview held back.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *List: the list.
func heldState(t *testing.T) *List {
	t.Helper()

	found := catalog.Results{Tracks: []catalog.Track{
		{Source: soundcloudKey, Ref: previewRef, Title: "Teaser"},
		{Source: soundcloudKey, Ref: playsRef, Title: "Night Drive"},
	}}

	l := restarted(t, 30, "", []search.Participant{{
		Searcher: &library.Searcher{Reply: library.AnswerWith(0, found, nil)}, Key: soundcloudKey,
		Name: "SoundCloud", InSearch: true,
	}})
	l.avail = previewGone
	require.True(t, l.Answer(soundcloudKey, &search.Answer{Results: found}))

	return l
}

// TestSearchCursorSkipsHeldBack covers where the cursor starts. It starts on the first row that
// plays in full, past a first track SoundCloud serves as a preview alone. It starts on the first
// row when no row plays.
func TestSearchCursorSkipsHeldBack(t *testing.T) {
	t.Parallel()

	l := heldState(t)

	track, ok := l.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Night Drive", track.Title, "the cursor starts past the preview")

	l.avail = func(*catalog.Track) catalog.Availability { return catalog.Unavailable }

	track, ok = l.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, "Teaser", track.Title, "with no row that plays, the cursor starts on the first")
}

// TestHeldBackText covers what a track's row shows at its right:
//   - the length alone for a track that plays.
//   - unavailable in place of the length for a video of a kind that declares videos.
//   - the length beside why for any other source's track.
func TestHeldBackText(t *testing.T) {
	t.Parallel()

	track := catalog.Track{Source: soundcloudKey, Ref: previewRef, Duration: designtest.MinSec(5, 29)}

	length, label, held := heldBackText(&track, catalog.Available, drivers)
	assert.Equal(t, "5:29", length)
	assert.Empty(t, label)
	assert.False(t, held)

	length, label, held = heldBackText(&track, catalog.PreviewOnly, drivers)
	assert.Equal(t, "5:29", length)
	assert.Equal(t, catalog.PreviewOnly.String(), label)
	assert.True(t, held)

	video := catalog.Track{Source: accounts.YouTubeKey, Ref: "v1", Duration: designtest.MinSec(5, 29)}

	length, label, held = heldBackText(&video, catalog.Unavailable, drivers)
	assert.Equal(t, table.Unavailable, length)
	assert.Empty(t, label)
	assert.True(t, held)

	clip := catalog.Track{Source: "clips:2", Ref: "c1", Duration: designtest.MinSec(5, 29)}

	length, _, _ = heldBackText(&clip, catalog.Unavailable, clipKinds)
	assert.Equal(t, table.Unavailable, length, "a kind that declares videos")

	length, label, _ = heldBackText(&video, catalog.Unavailable, clipKinds)
	assert.Equal(t, "5:29", length, "a kind named youtube that declares no videos")
	assert.Equal(t, catalog.Unavailable.String(), label)
}

// TestSearchCounts covers the panel title's counts. Matches count only from finished sources, which
// answered, timed out, or failed. Sources out of search are left out. The counts also use the
// singular words.
func TestSearchCounts(t *testing.T) {
	t.Parallel()

	group := func(name string, status groupStatus, found catalog.Results) Group {
		return Group{Source: search.Participant{Key: name, Name: name}, Results: found, status: status}
	}

	one := catalog.Results{Tracks: []catalog.Track{{Title: "Roygbiv"}}}
	many := catalog.Results{Tracks: make([]catalog.Track, 1284)}

	// tests lists each set of groups and the counts they give.
	tests := []struct {
		// name names the case.
		name string
		// groups are the groups of the search.
		groups []Group
		// want is the counts.
		want string
	}{
		{name: "no query", groups: nil, want: ""},
		{
			name: "board",
			groups: []Group{
				group("Local", statusDone, library.SearchResults()),
				group("Jellyfin", statusFailed, catalog.Results{}),
				group("Navidrome", statusSearching, catalog.Results{}),
				group("Plex", statusOut, catalog.Results{}),
			},
			want: "43 results · 2 of 3 sources",
		},
		{
			name: "timed out counts as finished",
			groups: []Group{
				group("Local", statusDone, one), group("Navidrome", statusTimedOut, catalog.Results{}),
			},
			want: "1 result · 2 of 2 sources",
		},
		{
			name:   "single source",
			groups: []Group{group("Navidrome", statusSearching, catalog.Results{})},
			want:   "0 results · 0 of 1 source",
		},
		{
			name:   "thousands",
			groups: []Group{group("Local", statusDone, many)},
			want:   "1,284 results · 1 of 1 source",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := New(available, drivers)
			l.groups = tt.groups

			assert.Equal(t, tt.want, l.Counts())
		})
	}
}

// TestNothingFound covers when a search counts as having found nothing. It does once every source
// it asked has finished and one of them answered. It never does while a source searches, once any
// answer holds a match, or before a query.
func TestNothingFound(t *testing.T) {
	t.Parallel()

	answered := Group{Err: nil, Results: catalog.Results{}, Took: time.Millisecond, status: statusDone}
	found := answered
	found.Results = library.SearchResults()
	waiting := Group{status: statusSearching}
	failed := Group{Err: library.ErrHTTP500, status: statusFailed}
	out := Group{status: statusOut}

	// tests lists each set of groups and whether it found nothing.
	tests := []struct {
		// name names the case.
		name string
		// groups are the search's groups.
		groups []Group
		// want is whether the search found nothing.
		want bool
	}{
		{name: "no query", groups: nil, want: false},
		{name: "every source answered", groups: []Group{answered, failed, out}, want: true},
		{name: "a source searches", groups: []Group{answered, waiting}, want: false},
		{name: "an answer holds a match", groups: []Group{answered, found}, want: false},
		{name: "no source answered", groups: []Group{failed, out}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := List{groups: tt.groups}
			assert.Equal(t, tt.want, l.nothingFound())
		})
	}
}

// TestSearchFormats covers the text the results show for an answer time, an album count, joined
// details, and a track length.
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

// TestSearchVideoText covers what a search counts and shows of a source whose tracks are videos.
//
// Its playlists count among its results, and a video shows its channel where another source's track
// shows its album. The user who posted a track shows for each kind that declares its users post its
// tracks, whatever its name.
func TestSearchVideoText(t *testing.T) {
	t.Parallel()

	found := library.YouTubeSearchResults()
	assert.Equal(t, 20, resultCount(&found))

	video := catalog.Track{Title: "Teardrop", Artist: "Massive Attack - Topic", Album: "Mezzanine"}
	youtube := Group{Source: search.Participant{Key: accounts.YouTubeKey, Name: "YouTube"}}
	navidrome := Group{Source: search.Participant{Key: "subsonic:1", Name: "Navidrome"}}

	assert.Equal(t, "Massive Attack - Topic", trackDetail(&youtube, &video, drivers), "a video shows its channel")
	assert.Equal(t, "Mezzanine", trackDetail(&navidrome, &video, drivers))

	soundcloud := Group{Source: search.Participant{Key: accounts.SoundCloudKey, Name: "SoundCloud"}}
	assert.Equal(t, "Massive Attack - Topic", trackDetail(&soundcloud, &video, drivers),
		"a SoundCloud track shows its uploader")

	clips := Group{Source: search.Participant{Key: "clips:2", Name: "Clips"}}
	assert.Equal(t, "Massive Attack - Topic", trackDetail(&clips, &video, clipKinds),
		"a kind that declares user posts shows its uploader")
	assert.Equal(t, "Mezzanine", trackDetail(&youtube, &video, clipKinds),
		"a kind named youtube that declares no user posts shows the album")
}
