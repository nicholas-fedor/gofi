// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lineup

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

	set := New(t.Context(), list)
	set.Tallied("s0", Albums, 1046)
	set.Tallied("s0", Artists, 336)
	set.Tallied("s0", Tracks, 8412)
	set.Tallied("s1", Playlists, 11)
	set.Tallied("s2", Albums, 0)
	set.Tallied("s2", Playlists, 14)

	// shown describes the counts the sidebar shows, -1 where it shows none.
	shown := func(kind Kind) []int {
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

	assert.Equal(t, []int{1046, -1, -1}, shown(Albums))
	assert.Equal(t, []int{336, -1, -1}, shown(Artists))
	assert.Equal(t, []int{8412, -1, -1}, shown(Tracks))
	assert.Equal(t, []int{-1, 11, 14}, shown(Playlists))

	count, counted := set.ownTotal(&list[2])
	assert.True(t, counted)
	assert.Equal(t, 14, count, "the YouTube card still counts its playlists")
}

// TestForgetEveryCount covers a removed source and one connected again losing the counts of
// every kind, not only its albums.
func TestForgetEveryCount(t *testing.T) {
	t.Parallel()

	list := mockSources(t, 3)
	set := New(t.Context(), list)
	kinds := []Kind{Albums, Artists, Tracks, Playlists}

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			set.Tallied(key, kind, 7)
		}
	}

	set.Drop("s1")
	set.Replace(&list[2])

	for _, key := range []string{"s1", "s2"} {
		for _, kind := range kinds {
			_, counted := set.Tally(key, kind)
			assert.False(t, counted, "%s kind %d", key, kind)
		}
	}
}

// TestCountsOf covers the counts a source's listings reported, by what they count, with a
// listing that reported no size left out.
func TestCountsOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, map[Kind]int{Albums: 1046, Artists: 336, Tracks: 8412},
		CountsOf(source.Totals{Albums: 1046, Artists: 336, Tracks: 8412}))
	assert.Equal(t, map[Kind]int{Albums: 2},
		CountsOf(source.Totals{Albums: 2, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}))
}
