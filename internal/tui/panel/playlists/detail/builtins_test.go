// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestLoadBuiltin covers loading Favorites and Recently played for their details, one track per
// favorite or play, and a failed load, which has no rows.
func TestLoadBuiltin(t *testing.T) {
	t.Parallel()

	lister := ownLister()
	rows := playliststest.OwnPlaylistRows()
	favs, recent := playlistRow(&rows[0]), playlistRow(&rows[1])

	msg, ok := loadBuiltin(t.Context(), 3, lister, &favs)().(TracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, uint64(3), msg.Gen)
	assert.Equal(t, library.FavoritesRef, msg.Ref)
	assert.Len(t, msg.Favorites, len(lister.Favs))
	assert.Equal(t, lister.Favs[0].AsTrack(), msg.Tracks[0])

	msg, ok = loadBuiltin(t.Context(), 3, lister, &recent)().(TracksMsg)
	require.True(t, ok)
	assert.Len(t, msg.Plays.Plays, playliststest.PlayCount)
	assert.Equal(t, library.PlayTrack(&lister.Plays.Plays[0]), msg.Tracks[0])

	failing := mocks.NewMockBuiltins(t)
	failing.EXPECT().Recent(t.Context()).Return(library.Plays{}, errRefused).Once()

	msg, ok = loadBuiltin(t.Context(), 3, failing, &recent)().(TracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, errRefused)
	assert.Nil(t, msg.Tracks)
	assert.Nil(t, msg.Plays.Plays)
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

	favs := builtinRig(t, 0).d
	numbers := favs.numbers()
	playing := queue.Item{
		Source: accounts.YouTubeKey, Ref: playliststest.LikedTracks()[playliststest.PlayingVideo].Ref, Title: "Dissolved Girl",
	}

	assert.Equal(t, []string{"◉", "In Rainbows", "Radiohead", "Local", "42:39"},
		builtinRow(favs, 1, numbers[1], &playing).Cells)
	assert.True(t, builtinRow(favs, 2, numbers[2], &playing).Playing)
	assert.True(t, builtinRow(favs, 5, numbers[5], &playing).Pending, "a favorite whose source is gone is dim")

	station := queue.Item{Source: source.RadioKey, Ref: "https://groove.example", Title: "SomaFM · Groove Salad"}
	assert.True(t, builtinRow(favs, 3, numbers[3], &station).Playing, "the station that plays is marked")
	assert.Equal(t, "Internet radio", builtinRow(favs, 3, numbers[3], &station).Cells[3])

	recent := builtinRig(t, 1).d
	plays := recent.numbers()

	assert.Equal(t, []string{"♪", "Dissolved Girl", "Massive Attack", "YouTube", "2 min ago"},
		builtinRow(recent, 0, plays[0], &playing).Cells)
	assert.True(t, builtinRow(recent, 0, plays[0], &playing).Playing)
	assert.False(t, builtinRow(recent, 1, plays[1], &playing).Playing, "an older play is not the one that plays")
	assert.True(t, builtinRow(recent, 12, plays[12], &playing).Pending)
	assert.Equal(t, "source removed", builtinRow(recent, 12, plays[12], &playing).Cells[3])

	short := &Detail{
		album: recent.album, list: detail.List{Tracks: recent.list.Tracks[:1]}, now: playliststest.RecentNow,
	}
	assert.Empty(t, builtinRow(short, 0, "♪", &playing).Cells[4], "a row whose play has not loaded says nothing")
}

// TestBuiltinMeta covers the meta row of Favorites, which counts its favorites of each kind.
//
// The meta row of Recently played counts the plays. Either one's meta row is blank before it loads.
func TestBuiltinMeta(t *testing.T) {
	t.Parallel()

	favs, recent := builtinRig(t, 0).d, builtinRig(t, 1).d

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

	rows := playliststest.OwnPlaylistRows()

	assert.Equal(t, noFavoritesCopy, builtinEmptyCopy(New(new(playlistRow(&rows[0])), &view.Runtime{}, &Deps{})))
	assert.Equal(t, noPlaysCopy, builtinEmptyCopy(New(new(playlistRow(&rows[1])), &view.Runtime{}, &Deps{})))
}

// TestBuiltinDetail covers what a detail of gofi's own lists is.
//
// Favorites and Recently played are built in. Their rows show their sources and their kinds'
// icons. Each queues its tracks that can still play, and each item records the list as where it was
// queued from. Favorites queues from the station's row the first track after it that can play.
// Recently played queues nothing for a station's play, a play whose source is gone, or a play
// whose availability is not known. One of the user's own playlists has a key line that lists its
// keys. Any other playlist is neither.
func TestBuiltinDetail(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).d
	assert.Equal(t, library.FavoritesRef, favs.builtin())
	assert.False(t, favs.own())
	assert.True(t, favs.sourced())
	assert.Equal(t, []string{"♪", "◉", "♪", "◎", "♫"}, favs.numbers()[:5])
	assert.Equal(t, favoritesHint, detailHint(favs))

	item, ok := favs.openList().Item(0)
	require.True(t, ok)
	assert.Equal(t, catalog.Origin{Source: source.PlaylistsKey, Ref: library.FavoritesRef}, item.From)

	items, start := favs.openList().Queue(3)
	require.Less(t, start, len(items))
	assert.Equal(t, "Hyperballad", items[start].Title, "the first track after the station that can play")

	recent := builtinRig(t, 1).d
	assert.Equal(t, library.RecentRef, recent.builtin())
	assert.Equal(t, []string{"♪", "♪", "◎"}, recent.numbers()[:3])
	assert.Equal(t, detail.BackHint, detailHint(recent))

	item, ok = recent.openList().Item(1)
	require.True(t, ok)
	assert.Equal(t, "Teardrop", item.Title)
	assert.Equal(t, catalog.Origin{Source: source.PlaylistsKey, Ref: library.RecentRef}, item.From)

	_, ok = recent.openList().Item(2)
	assert.False(t, ok, "a station's play queues no track")

	_, ok = recent.openList().Item(12)
	assert.False(t, ok, "a play whose source is gone queues nothing")

	recent.plays.Found = recent.plays.Found[:1]
	_, ok = recent.openList().Item(1)
	assert.False(t, ok, "a play whose availability is not known queues nothing")

	late := builtinRig(t, playliststest.OwnCursor).d
	assert.Empty(t, late.builtin())
	assert.True(t, late.own())
	assert.True(t, late.sourced())
	assert.Equal(t, ownPlaylistHint, detailHint(late))
	assert.Equal(t, "1", late.numbers()[0])

	other := likedRig(t).d
	assert.False(t, other.own() || other.sourced())
	assert.Equal(t, detail.BackHint, detailHint(other))

	known := favoriteRefs{favs.list.Tracks[0].Ref: true, late.list.Tracks[0].Ref: true}
	assert.False(t, favs.marked(0, known), "Favorites marks none of its rows")
	assert.True(t, late.marked(0, known))
	assert.False(t, late.marked(1, known))
	assert.False(t, late.marked(len(late.list.Tracks), known))
}

// TestEntryOrigins covers the origin of each entry of a gofi playlist.
//
// An entry's origin is its source's name as the sidebar lists it, or why it cannot play, which is
// "source removed" or "missing". Its origin is empty for an availability gofi does not know.
func TestEntryOrigins(t *testing.T) {
	t.Parallel()

	// entry builds an entry of a source with an availability.
	entry := func(key string, found availability.Availability) playlists.Entry {
		return playlists.Entry{Item: queue.Item{Source: key}, Availability: found}
	}

	origins := entryOrigins([]playlists.Entry{
		entry(source.LocalKey, availability.Available), entry(playliststest.GoneServerKey, availability.SourceGone),
		entry(source.LocalKey, availability.Missing), entry(accounts.YouTubeKey, availability.Available),
	}, sourceName)

	assert.Equal(t, []string{"Local", "source removed", "missing", "YouTube"}, origins)
	assert.Empty(t, originName(availability.Availability(9), source.LocalKey, nil))
}

// TestFavoriteLength covers the length a favorite's row shows: a track's, an album's in total
// minutes, and nothing for an artist or a station.
func TestFavoriteLength(t *testing.T) {
	t.Parallel()

	track := favorites.Favorite{Kind: favorites.KindTrack, Duration: designtest.MinSec(4, 50)}
	album := favorites.Favorite{Kind: favorites.KindAlbum, Duration: designtest.MinSec(74, 26)}
	artist := favorites.Favorite{Kind: favorites.KindArtist}

	assert.Equal(t, "4:50", favoriteLength(&track))
	assert.Equal(t, "74:26", favoriteLength(&album))
	assert.Empty(t, favoriteLength(&artist))
}

// TestFavoritePlays covers which favorites the current item plays: a track by its source and
// Ref, a station by its name, and never an album, an artist or a kind gofi does not know.
func TestFavoritePlays(t *testing.T) {
	t.Parallel()

	track := favorites.Favorite{Source: source.LocalKey, Ref: "/a.flac", Kind: favorites.KindTrack}
	album := favorites.Favorite{Source: source.LocalKey, Ref: "al", Kind: favorites.KindAlbum}
	station := favorites.Favorite{Source: source.RadioKey, Title: "NTS Radio 1", Kind: favorites.KindStation}

	assert.True(t, favoritePlays(&track, &queue.Item{Source: source.LocalKey, Ref: "/a.flac"}))
	assert.False(t, favoritePlays(&track, &queue.Item{}), "nothing plays")
	assert.True(t, favoritePlays(&station, &queue.Item{Source: source.RadioKey, Title: "NTS Radio 1"}))
	assert.False(t, favoritePlays(&album, &queue.Item{Source: source.LocalKey, Ref: "al"}))
	assert.False(t, favoritePlays(&favorites.Favorite{Kind: favorites.Kind(9)}, &queue.Item{}))
}

// TestKindIcon covers the icon of a favorite's kind, as the sidebar shows the view of that kind,
// and the track's for a kind gofi does not know.
func TestKindIcon(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"◉", "♫", "◎", "♪", "♪"}, []string{
		kindIcon(favorites.KindAlbum), kindIcon(favorites.KindArtist), kindIcon(favorites.KindStation),
		kindIcon(favorites.KindTrack), kindIcon(favorites.Kind(9)),
	})
}

// TestFavoriteOrigins covers the source each favorite names: its source's name, Internet radio
// for a station, or why it cannot play.
func TestFavoriteOrigins(t *testing.T) {
	t.Parallel()

	favs := []favorites.Favorite{
		{Source: source.LocalKey, Availability: availability.Available},
		{Source: source.RadioKey, Availability: availability.Available},
		{Source: playliststest.GoneServerKey, Availability: availability.SourceGone},
		{Source: source.LocalKey, Availability: availability.Missing},
	}

	assert.Equal(t, []string{"Local", "Internet radio", "source removed", "missing"}, favoriteOrigins(favs, sourceName))
}
