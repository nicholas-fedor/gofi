// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// TestDetailLoads covers the loader asking for the playlist's own Ref under the context it is
// given.
//
// Land keeps only the answer for the open playlist in the latest generation, with the entries,
// favorites and plays it carries. A YouTube playlist's videos name no sources. A failed answer
// lands with its error and no tracks.
func TestDetailLoads(t *testing.T) {
	t.Parallel()

	liked := playlistRow(&playliststest.YouTubePlaylistRows()[0])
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

// TestDetailPlayFails covers a play the controller refuses, whose failure the call reports.
func TestDetailPlayFails(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	r.ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errRefused).Once()

	msg, ok := r.d.play()().(calledMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestDetailWaitsForTracks covers playing and adding doing nothing before the tracks load.
func TestDetailWaitsForTracks(t *testing.T) {
	t.Parallel()

	liked := playlistRow(&playliststest.YouTubePlaylistRows()[0])
	s := New(&liked, &view.Runtime{}, &Deps{})

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
	assert.Nil(t, s.addAlbum())
	items, _ := s.openList().Queue(0)
	assert.Empty(t, items)
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail.
//
// Enter plays the entries that can still play from the one under the cursor, or from the first
// after it that can. An entry that cannot play is not added, and a adds one that can.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	entries := playliststest.LateNightEntries()
	playable, _ := (&Detail{entries: entries}).openList().Queue(0)
	require.Len(t, playable, playliststest.LateNightTracks-2, "both Glory Box entries come from the removed server")

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, playable, 4).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, []queue.Item{entries[5].Item}).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, playable).Return(nil).Once(),
	)

	open := r.d
	assert.Nil(t, open.play()())

	open.list.Pos.Cursor = 4
	assert.Nil(t, open.play()(), "the first entry after Glory Box plays")
	assert.Nil(t, open.addTrack(), "an entry whose source is gone is not added")

	open.list.Pos.Cursor = 5
	assert.Nil(t, open.addTrack()())
	assert.Nil(t, open.addAlbum()())

	open.entries = []playlists.Entry{}

	items, start := open.openList().Queue(0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "an empty playlist plays nothing")
}

// TestFavoritesPlay covers playing Favorites from its detail.
//
// Enter on a track plays its tracks that can still play from it. a on a station adds nothing, and a
// on a track adds it. A adds every track that can play. Each names Favorites as where it was queued
// from.
func TestFavoritesPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	open := r.d
	queued, _ := open.openList().Queue(0)
	first, ok := open.openList().Item(0)
	require.True(t, ok)

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, queued, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, []queue.Item{first}).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, queued).Return(nil).Once(),
	)

	assert.Nil(t, open.play()())
	assert.Nil(t, open.addTrack()())
	assert.Nil(t, open.addAlbum()())

	open.list.Pos.Cursor = 3
	assert.Nil(t, open.addTrack(), "a station goes in no queue as a track")
	assert.Equal(t, queued, open.queue())
}

// TestSoundCloudDetail covers a SoundCloud playlist's tracks that do not play in full: enter and
// a on them play and queue nothing, and playing the playlist leaves them out.
func TestSoundCloudDetail(t *testing.T) {
	t.Parallel()

	open := soundCloudDetail(t)

	assert.True(t, open.heldBack())
	assert.Nil(t, open.play(), "enter on a preview plays nothing")
	assert.Nil(t, open.addTrack(), "a on a preview queues nothing")

	items := open.queue()
	require.Len(t, items, 1, "playing the playlist leaves the held-back tracks out")
	assert.Equal(t, "soundcloud:tracks:1", items[0].Ref)

	open.list.Tracks = open.list.Tracks[:2]
	assert.Nil(t, open.addAlbum(), "no track can play")

	open.list.Pos.Cursor = 1
	assert.True(t, open.heldBack())
	assert.Nil(t, open.play(), "no track from the cursor on can play")
}

// TestAddAll covers adding items to the queue, and the controller's refusal, wrapped.
func TestAddAll(t *testing.T) {
	t.Parallel()

	ctrl := viewmocks.NewMockPlayer(t)
	items := queue.OfList(playliststest.LikedTracks()[:1], catalog.Origin{Source: accounts.YouTubeKey, Ref: "PL1"})

	ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, []queue.Item(nil)).Return(errRefused).Once()

	require.NoError(t, AddAll(t.Context(), ctrl, items))
	require.ErrorIs(t, AddAll(t.Context(), ctrl, nil), errRefused)
}

// TestEmptyTracks covers the answer that holds no tracks yet, for its playlist and generation.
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
// its entries from gofi's own playlists. Each row names its source as the sidebar does, or why it
// cannot play.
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
// It covers the failures: a Ref that names no playlist, and a playlist the library does not hold.
func TestLoadEntries(t *testing.T) {
	t.Parallel()

	lib := ownLibrary()
	late := playlistRow(&playliststest.OwnPlaylistRows()[playliststest.OwnCursor])

	msg, ok := loadEntries(t.Context(), 4, lib, &late)().(TracksMsg)
	require.True(t, ok)
	require.NoError(t, msg.Err)
	assert.Equal(t, uint64(4), msg.Gen)
	assert.Equal(t, source.PlaylistsKey, msg.Key)
	assert.Equal(t, late.Ref, msg.Ref)
	require.Len(t, msg.Entries, playliststest.LateNightTracks)
	require.Len(t, msg.Tracks, playliststest.LateNightTracks)
	assert.Equal(t, library.Track(&msg.Entries[3].Item), msg.Tracks[3])

	bad := catalog.Album{Source: source.PlaylistsKey, Ref: "nope"}

	msg, ok = loadEntries(t.Context(), 4, lib, &bad)().(TracksMsg)
	require.True(t, ok)
	require.Error(t, msg.Err)
	assert.Nil(t, msg.Entries)

	other := catalog.Album{Source: source.PlaylistsKey, Ref: library.Ref(99)}

	msg, ok = loadEntries(t.Context(), 4, lib, &other)().(TracksMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.Err, playlists.ErrNoPlaylist)
	assert.Nil(t, msg.Entries)
	assert.Nil(t, msg.Tracks)
}
