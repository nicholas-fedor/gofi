// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestBuiltinDetail covers what a detail of gofi's own lists is: Favorites and Recently played,
// built in, whose rows name their sources and show their kinds' icons, one of the user's own
// playlists, whose key line names its keys, and any other playlist, which neither.
func TestBuiltinDetail(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)
	assert.Equal(t, favoritesRef, favs.builtin())
	assert.False(t, favs.own())
	assert.True(t, favs.sourced())
	assert.Equal(t, []string{"♪", "◉", "♪", "◎", "♫"}, favs.numbers()[:5])
	assert.Equal(t, favoritesHint, detailHint(favs))
	assert.Equal(t, noFavoritesCopy, builtinEmptyCopy(favs))

	recent := boardRecentDetail(t)
	assert.Equal(t, recentRef, recent.builtin())
	assert.Equal(t, []string{"♪", "♪", "◎"}, recent.numbers()[:3])
	assert.Equal(t, albumdetail.BackHint, detailHint(recent))
	assert.Equal(t, noPlaysCopy, builtinEmptyCopy(recent))

	late := boardLateNight(t)
	assert.Empty(t, late.builtin())
	assert.True(t, late.own())
	assert.Equal(t, ownPlaylistHint, detailHint(late))
	assert.Equal(t, "1", late.numbers()[0])

	other := likedMusicDetail(t)
	assert.False(t, other.own() || other.sourced())
	assert.Equal(t, albumdetail.BackHint, detailHint(other))

	marks := &favoriteMarks{}
	marks.set(trackMark(favs.list.Tracks[0].Source, favs.list.Tracks[0].Ref), true)
	assert.False(t, favs.marked(0, marks), "Favorites marks none of its rows")

	marks.set(trackMark(late.list.Tracks[0].Source, late.list.Tracks[0].Ref), true)
	assert.True(t, late.marked(0, marks))
	assert.False(t, late.marked(len(late.list.Tracks), marks))
}

// TestBuiltinQueue covers what Favorites and Recently played queue: their tracks that can still
// play, naming the list as where they were queued from, from the row under the cursor or the first
// after it that can, and nothing for a station, a row past the end or another playlist.
func TestBuiltinQueue(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)

	item, ok := favs.builtinItem(0)
	require.True(t, ok)
	assert.Equal(t, "Reckoner", item.Title)
	assert.Equal(t, playback.Origin{Source: sources.PlaylistsKey, Ref: favoritesRef}, item.From)

	for _, at := range []int{1, 3, 5, -1, len(favs.list.Tracks)} {
		_, ok = favs.builtinItem(at)
		assert.False(t, ok, "row %d plays no track", at)
	}

	items, start := favs.builtinStart(3)
	require.NotEmpty(t, items)
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	items, start = favs.builtinStart(len(favs.list.Tracks))
	assert.Len(t, items, start, "no track plays from past the end")

	recent := boardRecentDetail(t)

	_, ok = recent.builtinItem(2)
	assert.False(t, ok, "a station's play queues no track")

	_, ok = recent.builtinItem(12)
	assert.False(t, ok, "a play whose source is gone queues nothing")

	item, ok = recent.builtinItem(1)
	require.True(t, ok)
	assert.Equal(t, "Teardrop", item.Title)

	_, ok = likedMusicDetail(t).builtinItem(0)
	assert.False(t, ok, "another playlist is no list of gofi's own")
}

// TestPlaylistDetailTitle covers the title of a playlist's detail, which never takes the
// favorite's mark, even when an album with the playlist's Ref is a favorite.
func TestPlaylistDetailTitle(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	detail := likedMusicDetail(t)
	marks := &favoriteMarks{}
	marks.set(albumMark(&detail.album), true)

	cv := canvas.New(96, 29, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}

	drawPlaylistDetail(cv, &area, detail, &playback.State{}, nil, marks, pal)

	title := strings.Split(cv.Plain(), "\n")[2]
	assert.Contains(t, title, detail.album.Title+" ")
	assert.NotContains(t, title, style.GlyphFavorite, "a playlist is no favorite")

	assert.Equal(t, favorites.KindStation, rowOf(favorites.KindStation).kind)
}
