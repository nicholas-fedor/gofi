// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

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
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// TestOpenDetail covers enter on a playlist, which opens its detail fitted to the panel. It asks
// the playlist's source for the playlist's own tracks, not an album's, under the view's
// generation. The tracks land and set the source's status under the lineup's generation.
func TestOpenDetail(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))

	assert.Nil(t, r.s.openDetail(), "the cursor is on no loaded playlist")

	r.open(t)
	r.openAt(t, 0)

	_, gen := r.s.generation()
	open := r.s.detail

	assert.Equal(t, []string{playliststest.LikedRef}, lister.Asked)
	assert.Equal(t, gen, open.list.Gen)
	assert.Equal(t, 15, open.list.Rows)
	assert.Len(t, open.list.Tracks, playliststest.LikedVideos)
	assert.Nil(t, open.origins, "a YouTube playlist's videos all play from YouTube")
	assert.Equal(t, report{err: nil, key: accounts.YouTubeKey, gen: lineupGen}, r.lineup.reports[1])
}

// TestBuiltinDetails covers the details of gofi's own lists. Favorites and Recently played load
// their rows from the source's built-in lists. Late Night loads its entries from gofi's own
// playlists. Each row names its source as the sidebar does, or why it cannot play.
func TestBuiltinDetails(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).s.detail
	assert.Len(t, favs.favorites, len(playliststest.BoardFavorites()))
	assert.Equal(t, []string{"Local", "Local", "YouTube", "Internet radio", "Navidrome", "source removed"},
		favs.origins[:6])

	recent := builtinRig(t, 1).s.detail
	assert.Len(t, recent.plays.Plays, playliststest.PlayCount)
	assert.Equal(t, "Internet radio", recent.origins[2])
	assert.Equal(t, "source removed", recent.origins[12])

	late := builtinRig(t, playliststest.OwnCursor).s.detail
	require.Len(t, late.entries, playliststest.LateNightTracks)
	assert.Equal(t, []string{"YouTube", "Navidrome", "YouTube", "Local", "source removed"}, late.origins[:5])
	assert.Equal(t, late.entries[0].Item.Title, late.list.Tracks[0].Title)
}

// TestStaleDetailTracks covers tracks that no longer belong to the open detail. An answer from an
// older generation, for another playlist or of another source is dropped without a status. With
// no detail open, every answer is dropped.
func TestStaleDetailTracks(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	_, gen := r.s.generation()
	reports := len(r.lineup.reports)

	for _, msg := range []tracksMsg{
		emptyTracks(accounts.YouTubeKey, playliststest.LikedRef, gen-1),
		emptyTracks(accounts.YouTubeKey, "PLboard07", gen),
		emptyTracks(designtest.ServerKey, playliststest.LikedRef, gen),
	} {
		cmd, ok := r.s.Update(msg)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	assert.Len(t, r.s.detail.list.Tracks, playliststest.LikedVideos, "the stale answers are dropped")
	assert.Len(t, r.lineup.reports, reports)

	r.s.Close()
	r.s.landDetail(new(emptyTracks(accounts.YouTubeKey, playliststest.LikedRef, gen)))
	assert.Len(t, r.lineup.reports, reports)
}

// TestDetailFails covers tracks that do not load, whose failure sets the source's status and
// leaves the detail open with no tracks.
func TestDetailFails(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	r.open(t)

	lister.Err = errRefused
	r.s.playlists.Point(0)
	settle(t, r.s, r.s.openDetail())

	require.True(t, r.s.Detailed())
	assert.False(t, r.s.Loaded())
	require.ErrorIs(t, r.s.detail.list.Err, errRefused)
	require.ErrorIs(t, r.lineup.reports[len(r.lineup.reports)-1].err, errRefused)
}

// TestReloadDetail covers loading the open detail's tracks again: nothing while no detail shows
// or once the view's source is gone, and the rows dropped until the answer lands.
func TestReloadDetail(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)

	assert.Nil(t, r.s.reloadDetail(), "no open shows")

	r.openAt(t, 0)

	cmd := r.s.reloadDetail()
	require.NotNil(t, cmd)
	assert.False(t, r.s.Loaded(), "the open shows its loading row")

	settle(t, r.s, cmd)
	assert.True(t, r.s.Loaded())

	r.listed = nil
	assert.Nil(t, r.s.reloadDetail())
	assert.Nil(t, r.s.refreshDetail())
}

// TestRefreshDetail covers asking again for the rows of a detail of gofi's own lists, which
// keeps the rows it shows until the answer lands, and nothing for another source's playlist.
func TestRefreshDetail(t *testing.T) {
	t.Parallel()

	assert.Nil(t, likedRig(t).s.refreshDetail(), "a YouTube playlist keeps its videos")

	r := newRig(t, nil)
	assert.Nil(t, r.s.refreshDetail(), "no open shows")

	for _, row := range []int{0, playliststest.OwnCursor} {
		r = builtinRig(t, row)
		r.s.detail.list.Pos.Cursor = 3

		cmd := r.s.refreshDetail()
		require.NotNil(t, cmd)
		assert.True(t, r.s.Loaded(), "the rows stay until the answer lands")

		settle(t, r.s, cmd)
		assert.Equal(t, 3, r.s.detail.list.Pos.Cursor)
	}
}

// TestDeletedPlaylist covers the detail of one of gofi's own playlists that a command deleted,
// which closes without a status.
func TestDeletedPlaylist(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	reports := len(r.lineup.reports)
	_, gen := r.s.generation()

	msg := emptyTracks(source.PlaylistsKey, library.Ref(playliststest.LateNightID), gen)
	msg.err = playlists.ErrNoPlaylist

	r.s.landDetail(&msg)

	assert.False(t, r.s.Detailed())
	assert.Len(t, r.lineup.reports, reports)
}

// TestLoadEntries covers loading every entry of one of gofi's own playlists for its detail, one
// track per entry. It covers the failures: a Ref that names no playlist, and a playlist the
// library does not hold.
func TestLoadEntries(t *testing.T) {
	t.Parallel()

	lib := ownLibrary()
	late := AlbumOf(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	msg, ok := loadEntries(t.Context(), 4, lib, &late)().(tracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(4), msg.gen)
	assert.Equal(t, source.PlaylistsKey, msg.key)
	assert.Equal(t, late.Ref, msg.ref)
	require.Len(t, msg.entries, playliststest.LateNightTracks)
	require.Len(t, msg.tracks, playliststest.LateNightTracks)
	assert.Equal(t, library.Track(&msg.entries[3].Item), msg.tracks[3])

	bad := catalog.Album{Source: source.PlaylistsKey, Ref: "nope"}

	msg, ok = loadEntries(t.Context(), 4, lib, &bad)().(tracksMsg)
	require.True(t, ok)
	require.Error(t, msg.err)
	assert.Nil(t, msg.entries)

	other := catalog.Album{Source: source.PlaylistsKey, Ref: library.Ref(99)}

	msg, ok = loadEntries(t.Context(), 4, lib, &other)().(tracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, playlists.ErrNoPlaylist)
	assert.Nil(t, msg.entries)
	assert.Nil(t, msg.tracks)
}

// TestEntryOrigins covers the source each entry of a gofi playlist names. An entry names its
// source's name as the sidebar lists it, or why it cannot play: source removed or missing. It
// names nothing for an availability gofi does not know.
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

// TestEntryQueueFrom covers the queue items of a gofi playlist's entries that can still play.
// They start from the one at an entry or the first after it that can, or past the end when none
// can.
func TestEntryQueueFrom(t *testing.T) {
	t.Parallel()

	entries := playliststest.LateNightEntries()

	items, start := (&openPlaylist{entries: entries}).queueFrom(4)
	assert.Len(t, items, playliststest.LateNightTracks-2)
	assert.Equal(t, 4, start, "the entry after Glory Box plays first")
	assert.Equal(t, entries[5].Item, items[start])

	items, start = (&openPlaylist{entries: entries[4:5]}).queueFrom(0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "no entry can play")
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

// TestKindIcon covers the icon of each kind of favorite, as the sidebar shows the view of that
// kind, and the track's for a kind gofi does not know.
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
