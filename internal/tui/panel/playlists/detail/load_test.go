// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestDetailLoads covers the loader asking for the playlist's own Ref under the context it is
// given.
//
// Land keeps only the answer for the open playlist in the latest generation, with its entries,
// favorites and plays. A YouTube playlist's videos have no origins. A failed answer is kept with
// its error and no tracks.
func TestDetailLoads(t *testing.T) {
	t.Parallel()

	liked := playliststest.YouTubePlaylistRows()[0]
	s := New(&liked, &view.Runtime{}, testDeps(t, nil, nil))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var asked string

	cmd := s.load(ctx, 2, func(ctx context.Context, ref string) ([]catalog.Track, error) {
		asked = ref

		return playliststest.LikedTracks(), ctx.Err()
	})

	msg, ok := cmd().(TracksMsg)
	require.True(t, ok)

	assert.Equal(t, playliststest.LikedRef, asked)
	require.ErrorIs(t, msg.Err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, accounts.YouTubeKey, msg.Key)
	assert.Equal(t, uint64(2), msg.Gen)

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  TracksMsg
		want bool
	}{
		{"older generation", TracksMsg{Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Gen: 1}, false},
		{"other playlist", TracksMsg{Key: accounts.YouTubeKey, Ref: "PLx", Gen: 2}, false},
		{"other source", TracksMsg{Key: "subsonic:3", Ref: playliststest.LikedRef, Gen: 2}, false},
		{"open playlist", TracksMsg{
			Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Tracks: playliststest.LikedTracks(), Gen: 2,
			Entries: []playlists.Entry{{}}, Favorites: []favorites.Favorite{{}},
		}, true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, s.Land(&tt.msg), tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, playliststest.LikedVideos)
	assert.Len(t, s.entries, 1)
	assert.Len(t, s.favorites, 1)

	youtube := likedRig(t).d
	assert.Len(t, youtube.list.Tracks, playliststest.LikedVideos)
	assert.Nil(t, youtube.origins, "a YouTube playlist's videos all play from YouTube")

	s.start(3)

	assert.False(t, s.list.Loaded)
	assert.Nil(t, s.entries, "a new request drops the entries")
	assert.Nil(t, s.favorites)
	assert.Equal(t, uint64(3), s.list.Gen)

	failed := TracksMsg{Err: errRefused, Key: accounts.YouTubeKey, Ref: playliststest.LikedRef, Gen: 3}
	assert.True(t, s.Land(&failed), "a failed answer for the open playlist lands")
	require.ErrorIs(t, s.list.Err, errRefused)
	assert.Empty(t, s.list.Tracks)
}

// TestRefreshServer covers a server playlist's detail loading its tracks again, as it does after a
// change, while a detail of a source gofi does not change asks for nothing.
func TestRefreshServer(t *testing.T) {
	t.Parallel()

	changing := changingRig(t)
	lister := &playliststest.PlaylistLister{Tracks: changing.d.list.Tracks[:2]}

	msg, ok := changing.d.Refresh(t.Context(), 2, &Rows{Builtins: nil, Own: nil, Lists: lister})().(TracksMsg)
	require.True(t, ok)
	require.True(t, changing.d.Land(&msg))
	assert.Len(t, changing.d.list.Tracks, 2, "the tracks load again")
	assert.Equal(t, []string{"pl"}, lister.Asked)

	assert.Nil(t, likedRig(t).d.Refresh(t.Context(), 2, &Rows{Builtins: nil, Own: nil, Lists: youtubeLister()}))
}

// TestEmptyTracks covers the answer that has no tracks yet, for its playlist and generation.
func TestEmptyTracks(t *testing.T) {
	t.Parallel()

	msg := emptyTracks(accounts.YouTubeKey, playliststest.LikedRef, 7)

	assert.Equal(t, accounts.YouTubeKey, msg.Key)
	assert.Equal(t, playliststest.LikedRef, msg.Ref)
	assert.Equal(t, uint64(7), msg.Gen)
	require.NoError(t, msg.Err)
	assert.Nil(t, msg.Tracks)
}

// TestBuiltinDetails covers the details of gofi's own lists.
//
// Favorites and Recently played load their rows from the source's built-in lists. Late Night loads
// its entries from gofi's own playlists. Each row shows its source's name as the sidebar lists
// it, or why it cannot play.
func TestBuiltinDetails(t *testing.T) {
	t.Parallel()

	favs := builtinRig(t, 0).d
	assert.Len(t, favs.favorites, len(playliststest.BoardFavorites()))
	assert.Equal(t, []string{"Local", "Local", "YouTube", "Internet radio", "Navidrome", "source removed"},
		favs.origins[:6])

	recent := builtinRig(t, 1).d
	assert.Len(t, recent.plays.Plays, playliststest.PlayCount)
	assert.Equal(t, "Internet radio", recent.origins[2])
	assert.Equal(t, "source removed", recent.origins[12])

	late := builtinRig(t, playliststest.OwnCursor).d
	require.Len(t, late.entries, playliststest.LateNightTracks)
	assert.Equal(t, []string{"YouTube", "Navidrome", "YouTube", "Local", "source removed"}, late.origins[:5])
	assert.Equal(t, late.entries[0].Item.Title, late.list.Tracks[0].Title)
}

// TestLoadEntries covers loading every entry of one of gofi's own playlists for its detail, one
// track per entry.
//
// It covers the failures: a Ref that is no playlist's, and a playlist that is not in the library.
func TestLoadEntries(t *testing.T) {
	t.Parallel()

	lib := ownLibrary()
	late := playliststest.OwnPlaylistRows()[playliststest.OwnCursor]

	msg, ok := loadEntries(t.Context(), 4, lib, &late)().(TracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, uint64(4), msg.Gen)
	assert.Equal(t, source.PlaylistsKey, msg.Key)
	assert.Equal(t, late.Ref, msg.Ref)
	require.Len(t, msg.Entries, playliststest.LateNightTracks)
	require.Len(t, msg.Tracks, playliststest.LateNightTracks)
	assert.Equal(t, library.Track(&msg.Entries[3].Item), msg.Tracks[3])

	bad := catalog.Playlist{Source: source.PlaylistsKey, Ref: "nope"}

	msg, ok = loadEntries(t.Context(), 4, lib, &bad)().(TracksMsg)
	require.True(t, ok)
	require.Error(t, msg.Err)
	assert.Nil(t, msg.Entries)

	other := catalog.Playlist{Source: source.PlaylistsKey, Ref: library.Ref(99)}

	msg, ok = loadEntries(t.Context(), 4, lib, &other)().(TracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, playlists.ErrNoPlaylist)
	assert.Nil(t, msg.Entries)
	assert.Nil(t, msg.Tracks)
}
