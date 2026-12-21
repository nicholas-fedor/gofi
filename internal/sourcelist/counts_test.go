// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestSidebarCounts covers the sidebar's count of each source for each kind:
//   - a count a listing told.
//   - no count before one did.
//   - none for the local files' playlists.
//   - none but its playlists for a source that keeps playlists alone, even when an album listing
//     reported one.
func TestSidebarCounts(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	list[2].PlaylistsOnly = true

	set := NewFollower(list)
	set.Tallied("s0", CountAlbums, 1046)
	set.Tallied("s0", CountArtists, 336)
	set.Tallied("s0", CountTracks, 8412)
	set.Tallied("s1", CountPlaylists, 11)
	set.Tallied("s2", CountAlbums, 0)
	set.Tallied("s2", CountPlaylists, 14)

	// shown describes the counts the sidebar shows, with -1 for a place without one.
	shown := func(kind CountKind) []int {
		entries := set.SidebarChoices(kind)
		counts := make([]int, 0, len(entries))

		for _, entry := range entries {
			if !entry.Counted {
				entry.Count = -1
			}

			counts = append(counts, entry.Count)
		}

		return counts
	}

	assert.Equal(t, []int{1046, -1, -1}, shown(CountAlbums))
	assert.Equal(t, []int{336, -1, -1}, shown(CountArtists))
	assert.Equal(t, []int{8412, -1, -1}, shown(CountTracks))
	assert.Equal(t, []int{-1, 11, 14}, shown(CountPlaylists))

	count, counted := set.OwnTotal(&list[2])
	assert.True(t, counted)
	assert.Equal(t, 14, count, "the YouTube card still counts its playlists")
}

// TestForgetEveryCount covers a removed source and one connected again losing the counts of every
// kind, not only its albums.
func TestForgetEveryCount(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	set := NewFollower(list)
	kinds := []CountKind{CountAlbums, CountArtists, CountTracks, CountPlaylists}

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			set.Tallied(key, kind, 7)
		}
	}

	set.Drop("s1")
	set.Replace(&list[2])

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			_, counted := set.tally(key, kind)
			assert.False(t, counted, "%s kind %d", key, kind)
		}
	}
}

// TestCountsOf covers the counts a source's listings reported, by what they count, with a listing
// that reported no size left out.
func TestCountsOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, map[CountKind]int{CountAlbums: 1046, CountArtists: 336, CountTracks: 8412},
		CountsOf(source.Totals{Albums: 1046, Artists: 336, Tracks: 8412}))
	assert.Equal(t, map[CountKind]int{CountAlbums: 2},
		CountsOf(source.Totals{Albums: 2, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}))
}
