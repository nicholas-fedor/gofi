// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// everyBrowser is a browser that lists artists and tracks and drops its cached answers.
type everyBrowser struct {
	*mocks.MockBrowser
	*mocks.MockArtistBrowser
	*mocks.MockTrackBrowser

	// refreshes counts the calls to Refresh.
	refreshes int
}

// warmSearcher is a searcher that warms items and tells which tracks play in full.
type warmSearcher struct {
	*mocks.MockSearcher
	*mocks.MockWarmer
	*mocks.MockAvailabilityChecker
}

// warmLists is a source's playlists that warm items and tell which tracks play in full.
type warmLists struct {
	*mocks.MockPlaylistBrowser
	*mocks.MockWarmer
	*mocks.MockAvailabilityChecker
}

// Refresh counts the call.
func (b *everyBrowser) Refresh() {
	b.refreshes++
}

// TestWithCapabilities covers WithCapabilities reading each capability from the part that
// implements it.
//
// A plain browser and searcher give none, and keep the listings the connection already sets. A
// browser that lists artists and tracks and refreshes gives those. The searcher's warmer and
// availability come before the playlists', and a warmer the connection already has comes before
// both.
func TestWithCapabilities(t *testing.T) {
	t.Parallel()

	plain := WithCapabilities(&source.Connection{Browser: mocks.NewMockBrowser(t), Searcher: mocks.NewMockSearcher(t)})
	assert.Nil(t, plain.Artists)
	assert.Nil(t, plain.Tracks)
	assert.Nil(t, plain.Refresh)
	assert.Nil(t, plain.Warm)
	assert.Nil(t, plain.Avail)

	artists, tracks := mocks.NewMockArtistBrowser(t), mocks.NewMockTrackBrowser(t)
	set := WithCapabilities(&source.Connection{Browser: mocks.NewMockBrowser(t), Artists: artists, Tracks: tracks})
	assert.Same(t, artists, set.Artists, "the artists the connection sets stay")
	assert.Same(t, tracks, set.Tracks, "the tracks the connection sets stay")

	every := &everyBrowser{
		MockBrowser: mocks.NewMockBrowser(t), MockArtistBrowser: mocks.NewMockArtistBrowser(t),
		MockTrackBrowser: mocks.NewMockTrackBrowser(t), refreshes: 0,
	}
	searcher := &warmSearcher{
		MockSearcher: mocks.NewMockSearcher(t), MockWarmer: mocks.NewMockWarmer(t),
		MockAvailabilityChecker: mocks.NewMockAvailabilityChecker(t),
	}
	lists := &warmLists{
		MockPlaylistBrowser: mocks.NewMockPlaylistBrowser(t), MockWarmer: mocks.NewMockWarmer(t),
		MockAvailabilityChecker: mocks.NewMockAvailabilityChecker(t),
	}

	full := WithCapabilities(&source.Connection{Browser: every, Searcher: searcher, Lists: lists})
	assert.Same(t, every, full.Artists)
	assert.Same(t, every, full.Tracks)
	assert.Same(t, searcher, full.Warm, "the searcher warms before the playlists")
	assert.Same(t, searcher, full.Avail)

	full.Refresh()
	assert.Equal(t, 1, every.refreshes, "the refresh is the browser's")

	listed := WithCapabilities(&source.Connection{Browser: every, Searcher: mocks.NewMockSearcher(t), Lists: lists})
	assert.Same(t, lists, listed.Warm, "the playlists warm when the searcher does not")
	assert.Same(t, lists, listed.Avail)

	held := mocks.NewMockWarmer(t)
	kept := WithCapabilities(&source.Connection{Browser: every, Searcher: searcher, Warm: held})
	assert.Same(t, held, kept.Warm, "a warmer the connection holds stays")
	assert.Same(t, searcher, kept.Avail)
}

// TestAvailabilities covers the availability the map has for a track, and a track that is not in
// the map playing in full.
func TestAvailabilities(t *testing.T) {
	t.Parallel()

	held := Availabilities{"preview": catalog.PreviewOnly, "blocked": catalog.Unavailable}

	assert.Equal(t, catalog.PreviewOnly, held.Availability("preview"))
	assert.Equal(t, catalog.Unavailable, held.Availability("blocked"))
	assert.Equal(t, catalog.Available, held.Availability("other"))
	assert.Equal(t, catalog.Available, Availabilities(nil).Availability("other"))
}
