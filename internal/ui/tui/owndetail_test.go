// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// TestBuiltinDetail covers what a detail of gofi's own lists is: Favorites and Recently played,
// built in, whose rows name their sources and show their kinds' icons, one of the user's own
// playlists, whose key line names its keys, and any other playlist or album, which neither.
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
	assert.Equal(t, detailBackHint, detailHint(recent))
	assert.Equal(t, noPlaysCopy, builtinEmptyCopy(recent))

	late := boardLateNight(t)
	assert.Empty(t, late.builtin())
	assert.True(t, late.own())
	assert.Equal(t, ownPlaylistHint, detailHint(late))
	assert.Equal(t, "1", late.numbers()[0])

	album := detailBoardState(t)
	assert.False(t, album.own() || album.sourced())
	assert.Equal(t, detailBackHint, detailHint(album))

	marks := &favoriteMarks{}
	marks.set(trackMark(favs.tracks[0].Source, favs.tracks[0].Ref), true)
	assert.False(t, favs.marked(0, marks), "Favorites marks none of its rows")

	marks.set(trackMark(late.tracks[0].Source, late.tracks[0].Ref), true)
	assert.True(t, late.marked(0, marks))
	assert.False(t, late.marked(len(late.tracks), marks))
}

// TestBuiltinQueue covers what Favorites and Recently played queue: their tracks that can still
// play, naming the list as where they were queued from, from the row under the cursor or the first
// after it that can, and nothing for a station, an album or a row past the end.
func TestBuiltinQueue(t *testing.T) {
	t.Parallel()

	favs := boardFavoritesDetail(t)

	item, ok := favs.builtinItem(0)
	require.True(t, ok)
	assert.Equal(t, "Reckoner", item.Title)
	assert.Equal(t, playback.Origin{Source: gofi.Name, Ref: favoritesRef}, item.From)

	for _, at := range []int{1, 3, 5, -1, len(favs.tracks)} {
		_, ok = favs.builtinItem(at)
		assert.False(t, ok, "row %d plays no track", at)
	}

	items, start := favs.builtinStart(3)
	require.NotEmpty(t, items)
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	items, start = favs.builtinStart(len(favs.tracks))
	assert.Len(t, items, start, "no track plays from past the end")

	recent := boardRecentDetail(t)

	_, ok = recent.builtinItem(2)
	assert.False(t, ok, "a station's play queues no track")

	_, ok = recent.builtinItem(12)
	assert.False(t, ok, "a play whose source is gone queues nothing")

	item, ok = recent.builtinItem(1)
	require.True(t, ok)
	assert.Equal(t, "Teardrop", item.Title)

	album := detailBoardState(t)
	_, ok = album.builtinItem(0)
	assert.False(t, ok, "an album is no list of gofi's own")
}

// TestDrawDetailTitle covers the title of a detail, which a favorite album follows with the
// favorite's mark in the accent, cut to leave the mark room, and a playlist never does.
func TestDrawDetailTitle(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	album := sources.Album{Source: local.Name, Ref: "al", Title: "Mezzanine"}
	detail := &albumDetailState{album: album}
	marks := &favoriteMarks{}

	cv := canvas.New(12, 1, pal.base)
	drawDetailTitle(cv, 0, 0, 12, detail, marks, pal)
	assert.Equal(t, "Mezzanine   ", cv.Plain())

	marks.set(albumMark(&album), true)

	cv = canvas.New(12, 1, pal.base)
	drawDetailTitle(cv, 0, 0, 12, detail, marks, pal)
	assert.Equal(t, "Mezzanine * ", cv.Plain())
	assert.Equal(t, pal.accent, cv.StyleAt(10, 0))

	cv = canvas.New(8, 1, pal.base)
	drawDetailTitle(cv, 0, 0, 8, detail, marks, pal)
	assert.Equal(t, "Mezza… *", cv.Plain())

	detail.playlist = true
	cv = canvas.New(12, 1, pal.base)
	drawDetailTitle(cv, 0, 0, 12, detail, marks, pal)
	assert.Equal(t, "Mezzanine   ", cv.Plain(), "a playlist is no favorite")

	assert.Equal(t, favorites.KindStation, rowOf(favorites.KindStation).kind)
	assert.Equal(t, playback.Item{}, queued(&playback.State{}))
}
