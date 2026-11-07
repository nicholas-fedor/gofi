// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/mocks"
)

// TestLoadBuiltin covers loading Favorites and Recently played for their details, one track per
// favorite or play, and a failure, which carries no rows.
func TestLoadBuiltin(t *testing.T) {
	t.Parallel()

	lister := ownLister()
	rows := playlists.OwnPlaylistRows()
	favs, recent := AlbumOf(&rows[0]), AlbumOf(&rows[1])

	msg, ok := loadBuiltin(t.Context(), 3, lister, &favs)().(tracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(3), msg.gen)
	assert.Equal(t, library.FavoritesRef, msg.ref)
	assert.Len(t, msg.favorites, len(lister.Favs))
	assert.Equal(t, lister.Favs[0].AsTrack(), msg.tracks[0])

	msg, ok = loadBuiltin(t.Context(), 3, lister, &recent)().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, msg.plays.Plays, playlists.PlayCount)
	assert.Equal(t, library.PlayTrack(&lister.Plays.Plays[0]), msg.tracks[0])

	failing := mocks.NewMockBuiltins(t)
	failing.EXPECT().Recent(t.Context()).Return(library.Plays{}, errRefused).Once()

	msg, ok = loadBuiltin(t.Context(), 3, failing, &recent)().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
	assert.Nil(t, msg.tracks)
	assert.Nil(t, msg.plays.Plays)
}

// TestBuiltinRows covers the rows of Favorites and Recently played:
//   - A favorite's icon, title, artist, source and length.
//   - An album's length in total minutes.
//   - The playing marker on the favorite track and the favorite station that play.
//   - Dim rows for favorites and plays that cannot play.
//   - When a play started.
//   - The playing marker on the newest play alone, while it is of what plays.
func TestBuiltinRows(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	numbers := favs.numbers()
	playing := queue.Item{
		Source: accounts.YouTubeKey, Ref: playlists.LikedTracks()[playlists.PlayingVideo].Ref, Title: "Dissolved Girl",
	}

	assert.Equal(t, []string{"◉", "In Rainbows", "Radiohead", "Local", "42:39"},
		builtinRow(favs, 1, numbers[1], &playing).Cells)
	assert.True(t, builtinRow(favs, 2, numbers[2], &playing).Playing)
	assert.True(t, builtinRow(favs, 5, numbers[5], &playing).Pending, "a favorite whose source is gone is dim")

	station := queue.Item{Source: source.RadioKey, Ref: "https://groove.example", Title: "SomaFM · Groove Salad"}
	assert.True(t, builtinRow(favs, 3, numbers[3], &station).Playing, "the station that plays is marked")
	assert.Equal(t, "Internet radio", builtinRow(favs, 3, numbers[3], &station).Cells[3])

	recent := builtinRig(t, 1).s.detail
	plays := recent.numbers()

	assert.Equal(t, []string{"♪", "Dissolved Girl", "Massive Attack", "YouTube", "2 min ago"},
		builtinRow(recent, 0, plays[0], &playing).Cells)
	assert.True(t, builtinRow(recent, 0, plays[0], &playing).Playing)
	assert.False(t, builtinRow(recent, 1, plays[1], &playing).Playing, "an older play is not the one that plays")
	assert.True(t, builtinRow(recent, 12, plays[12], &playing).Pending)
	assert.Equal(t, "source removed", builtinRow(recent, 12, plays[12], &playing).Cells[3])

	short := &openPlaylist{
		album: recent.album, list: detail.List{Tracks: recent.list.Tracks[:1]}, now: playlists.RecentNow,
	}
	assert.Empty(t, builtinRow(short, 0, "♪", &playing).Cells[4], "a row whose play has not loaded says nothing")
}

// TestBuiltinMeta covers the meta row of Favorites, which counts each kind it holds. The meta row
// of Recently played counts the plays. Either one's meta row is blank before it loads.
func TestBuiltinMeta(t *testing.T) {
	t.Parallel()

	favs, recent := builtinRig(t, 0).s.detail, builtinRig(t, 1).s.detail

	assert.Equal(t, "128 tracks  ·  12 albums  ·  5 artists  ·  3 stations", meta(favs))
	assert.Equal(t, "1,204 plays", meta(recent))

	one := *favs
	one.favorites = one.favorites[:1]
	assert.Equal(t, "1 track", builtinMeta(&one), "a kind it holds none of is left out")

	recent.list.Loaded = false
	assert.Empty(t, builtinMeta(recent))
}

// TestBuiltinEmptyCopy covers the one row of Favorites or Recently played while it holds
// nothing.
func TestBuiltinEmptyCopy(t *testing.T) {
	t.Parallel()

	rows := playlists.OwnPlaylistRows()

	assert.Equal(t, noFavoritesCopy, builtinEmptyCopy(newDetail(new(AlbumOf(&rows[0])), &panel.Runtime{})))
	assert.Equal(t, noPlaysCopy, builtinEmptyCopy(newDetail(new(AlbumOf(&rows[1])), &panel.Runtime{})))
}

// TestBuiltinDetail covers what a detail of gofi's own lists is. Favorites and Recently played
// are built in, and their rows name their sources and show their kinds' icons. One of the user's
// own playlists has a key line that names its keys. Any other playlist is neither.
func TestBuiltinDetail(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	assert.Equal(t, library.FavoritesRef, favs.builtin())
	assert.False(t, favs.own())
	assert.True(t, favs.sourced())
	assert.Equal(t, []string{"♪", "◉", "♪", "◎", "♫"}, favs.numbers()[:5])
	assert.Equal(t, favoritesHint, detailHint(favs))

	recent := builtinRig(t, 1).s.detail
	assert.Equal(t, library.RecentRef, recent.builtin())
	assert.Equal(t, []string{"♪", "♪", "◎"}, recent.numbers()[:3])
	assert.Equal(t, detail.BackHint, detailHint(recent))

	late := builtinRig(t, playlists.OwnCursor).s.detail
	assert.Empty(t, late.builtin())
	assert.True(t, late.own())
	assert.True(t, late.sourced())
	assert.Equal(t, ownPlaylistHint, detailHint(late))
	assert.Equal(t, "1", late.numbers()[0])

	other := likedRig(t).s.detail
	assert.False(t, other.own() || other.sourced())
	assert.Equal(t, detail.BackHint, detailHint(other))

	known := favoriteRefs{favs.list.Tracks[0].Ref: true, late.list.Tracks[0].Ref: true}
	assert.False(t, favs.marked(0, known), "Favorites marks none of its rows")
	assert.True(t, late.marked(0, known))
	assert.False(t, late.marked(1, known))
	assert.False(t, late.marked(len(late.list.Tracks), known))
}

// TestBuiltinQueue covers what Favorites and Recently played queue. They queue their tracks that
// can still play, from the row under the cursor or the first after it that can. Each item names
// the list as where it was queued from. Nothing is queued for a station, a row past the end or
// another playlist.
func TestBuiltinQueue(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail

	item, ok := favs.builtinItem(0)
	require.True(t, ok)
	assert.Equal(t, "Reckoner", item.Title)
	assert.Equal(t, catalog.Origin{Source: source.PlaylistsKey, Ref: library.FavoritesRef}, item.From)

	for _, at := range []int{1, 3, 5, -1, len(favs.list.Tracks)} {
		_, ok = favs.builtinItem(at)
		assert.False(t, ok, "row %d plays no track", at)
	}

	items, start := favs.queueFrom(3)
	require.NotEmpty(t, items)
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	items, start = favs.queueFrom(len(favs.list.Tracks))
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
