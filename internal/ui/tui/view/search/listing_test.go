// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestResultsListed covers the albums and tracks the results hold, group by group, and an
// iteration that stops early.
func TestResultsListed(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	found := designtest.SearchResults()

	assert.Equal(t, found.Albums, slices.Collect(s.Albums()))
	assert.Equal(t, found.Tracks, slices.Collect(s.Tracks()))

	for range s.Albums() {
		break
	}

	for range s.Tracks() {
		break
	}

	assert.Empty(t, slices.Collect(newState(t, nil).Albums()))
}

// TestBox covers the search box showing the search while the view shows, with the input's focus
// lighting the caret. Otherwise the box is closed, also for a nil view.
func TestBox(t *testing.T) {
	t.Parallel()

	var none *State

	closed := Box{query: "", scope: "", kind: "", open: false, typing: false}
	assert.Equal(t, closed, none.Box())

	s := boardState(t, 15)
	assert.Equal(t, closed, s.Box())

	s.Open(15)
	assert.Equal(t, Box{query: "boards", scope: allSourcesName, kind: "", open: true, typing: true}, s.Box())

	s.Resume(15)
	assert.False(t, s.Box().typing)
}

// TestFocused covers the match under the cursor, by kind: the artist the cursor starts on, then
// an album and a track, and none of another kind.
func TestFocused(t *testing.T) {
	t.Parallel()

	s := boardState(t, 0)
	found := designtest.SearchResults()

	artist, ok := s.FocusedArtist()
	require.True(t, ok)
	assert.Equal(t, found.Artists[0], artist)

	_, ok = s.FocusedAlbum()
	assert.False(t, ok)

	s.move("down")

	album, ok := s.FocusedAlbum()
	require.True(t, ok)
	assert.Equal(t, found.Albums[0], album)

	_, ok = s.FocusedTrack()
	assert.False(t, ok)

	s.cursor = rowKey{key: "local", kind: kindTrack, index: 1}

	track, ok := s.FocusedTrack()
	require.True(t, ok)
	assert.Equal(t, found.Tracks[1], track)

	_, ok = s.FocusedArtist()
	assert.False(t, ok)

	_, ok = s.focusedPlaylist()
	assert.False(t, ok)
}
