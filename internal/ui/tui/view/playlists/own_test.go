// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestBuiltinDetail covers what a detail of gofi's own lists is: Favorites and Recently played,
// built in, whose rows name their sources and show their kinds' icons, one of the user's own
// playlists, whose key line names its keys, and any other playlist, which neither.
func TestBuiltinDetail(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	assert.Equal(t, gofi.FavoritesRef, favs.builtin())
	assert.False(t, favs.own())
	assert.True(t, favs.sourced())
	assert.Equal(t, []string{"♪", "◉", "♪", "◎", "♫"}, favs.numbers()[:5])
	assert.Equal(t, favoritesHint, detailHint(favs))

	recent := builtinRig(t, 1).s.detail
	assert.Equal(t, gofi.RecentRef, recent.builtin())
	assert.Equal(t, []string{"♪", "♪", "◎"}, recent.numbers()[:3])
	assert.Equal(t, albumdetail.BackHint, detailHint(recent))

	late := builtinRig(t, designtest.OwnCursor).s.detail
	assert.Empty(t, late.builtin())
	assert.True(t, late.own())
	assert.True(t, late.sourced())
	assert.Equal(t, ownPlaylistHint, detailHint(late))
	assert.Equal(t, "1", late.numbers()[0])

	other := likedRig(t).s.detail
	assert.False(t, other.own() || other.sourced())
	assert.Equal(t, albumdetail.BackHint, detailHint(other))

	known := favoriteRefs{favs.list.Tracks[0].Ref: true, late.list.Tracks[0].Ref: true}
	assert.False(t, favs.marked(0, known), "Favorites marks none of its rows")
	assert.True(t, late.marked(0, known))
	assert.False(t, late.marked(1, known))
	assert.False(t, late.marked(len(late.list.Tracks), known))
}

// TestBuiltinQueue covers what Favorites and Recently played queue: their tracks that can still
// play, naming the list as where they were queued from, from the row under the cursor or the first
// after it that can, and nothing for a station, a row past the end or another playlist.
func TestBuiltinQueue(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail

	item, ok := favs.builtinItem(0)
	require.True(t, ok)
	assert.Equal(t, "Reckoner", item.Title)
	assert.Equal(t, playback.Origin{Source: sources.PlaylistsKey, Ref: gofi.FavoritesRef}, item.From)

	for _, at := range []int{1, 3, 5, -1, len(favs.list.Tracks)} {
		_, ok = favs.builtinItem(at)
		assert.False(t, ok, "row %d plays no track", at)
	}

	items, start := favs.builtinStart(3)
	require.NotEmpty(t, items)
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	items, start = favs.builtinStart(len(favs.list.Tracks))
	assert.Len(t, items, start, "no track plays from past the end")

	recent := builtinRig(t, 1).s.detail

	_, ok = recent.builtinItem(2)
	assert.False(t, ok, "a station's play queues no track")

	_, ok = recent.builtinItem(12)
	assert.False(t, ok, "a play whose source is gone queues nothing")

	item, ok = recent.builtinItem(1)
	require.True(t, ok)
	assert.Equal(t, "Teardrop", item.Title)

	recent.plays.Found = recent.plays.Found[:1]
	assert.False(t, recent.playPlays(1), "a play whose availability is not known does not play")

	_, ok = likedRig(t).s.detail.builtinItem(0)
	assert.False(t, ok, "another playlist is no list of gofi's own")
}
