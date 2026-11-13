// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Refs of the SoundCloud tracks of the tests that do not play in full.
const (
	// previewRef is a track SoundCloud serves as a preview alone.
	previewRef = "soundcloud:tracks:preview"
	// blockedRef is a track SoundCloud blocks.
	blockedRef = "soundcloud:tracks:blocked"
)

// likedRig returns the view open on Liked Music's detail, as the playlist board shows it: its
// 412 videos loaded, with the cursor on the first.
func likedRig(t *testing.T) *rig {
	t.Helper()

	r := newRig(t, nil, youtubeSource(youtubeLister()))
	r.open(t)
	r.openAt(t, 0)

	return r
}

// builtinRig returns the view open on the detail of one of gofi's own lists: Favorites at row 0,
// Recently played at row 1, or Late Night at playliststest.OwnCursor.
func builtinRig(t *testing.T, row int) *rig {
	t.Helper()

	r, _, _ := ownRig(t)
	r.openAt(t, row)

	return r
}

// soundCloudAvailability reports the preview and the blocked track, as the SoundCloud source's
// listings say of them.
func soundCloudAvailability(_, ref string) catalog.Availability {
	switch ref {
	case previewRef:
		return catalog.PreviewOnly
	case blockedRef:
		return catalog.Unavailable
	default:
		return catalog.Available
	}
}

// soundCloudDetail returns the detail of a SoundCloud account's Likes, whose first track is a
// preview and whose second is blocked.
func soundCloudDetail(t *testing.T) *openPlaylist {
	t.Helper()

	likes := catalog.Album{Source: accounts.SoundCloudKey, Ref: "likes", Title: "Likes", Artist: "nick"}
	s := newDetail(&likes, &view.Runtime{Gone: soundCloudAvailability, Call: testCall(t)})
	s.list.Tracks = []catalog.Track{
		{
			Source: accounts.SoundCloudKey, Ref: previewRef, Title: "Teaser", Artist: "label",
			Duration: designtest.MinSec(0, 30),
		},
		{
			Source: accounts.SoundCloudKey, Ref: blockedRef, Title: "Locked Away", Artist: "label",
			Duration: designtest.MinSec(4, 0),
		},
		{Source: accounts.SoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive", Artist: "coastals"},
	}
	s.list.Loaded = true

	return s
}

// TestDetailLoads covers the loader asking for the playlist's own Ref under the context it is
// given. land keeps only the answer for the open playlist in the latest generation, with the
// entries, favorites and plays it carries.
func TestDetailLoads(t *testing.T) {
	t.Parallel()

	liked := AlbumOf(&playliststest.YouTubePlaylistRows()[0])
	s := newDetail(&liked, &view.Runtime{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var asked string

	cmd := s.load(ctx, 2, func(ctx context.Context, ref string) ([]catalog.Track, error) {
		asked = ref

		return playliststest.LikedTracks(), ctx.Err()
	})

	msg, ok := cmd().(tracksMsg)
	require.True(t, ok)

	assert.Equal(t, playliststest.LikedRef, asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, accounts.YouTubeKey, msg.key)
	assert.Equal(t, uint64(2), msg.gen)

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  tracksMsg
		want bool
	}{
		{"older generation", tracksMsg{key: accounts.YouTubeKey, ref: playliststest.LikedRef, gen: 1}, false},
		{"other playlist", tracksMsg{key: accounts.YouTubeKey, ref: "PLx", gen: 2}, false},
		{"other source", tracksMsg{key: "subsonic:3", ref: playliststest.LikedRef, gen: 2}, false},
		{"open playlist", tracksMsg{
			key: accounts.YouTubeKey, ref: playliststest.LikedRef, tracks: playliststest.LikedTracks(), gen: 2,
			entries: []playlists.Entry{{}}, favorites: []favorites.Favorite{{}},
		}, true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, s.land(&tt.msg), tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, playliststest.LikedVideos)
	assert.Len(t, s.entries, 1)
	assert.Len(t, s.favorites, 1)

	s.start(3)

	assert.False(t, s.list.Loaded)
	assert.Nil(t, s.entries, "a new request drops the entries")
	assert.Nil(t, s.favorites)
	assert.Equal(t, uint64(3), s.list.Gen)
}

// TestDetailKeys covers the playlist detail's keys. Enter plays the playlist from the cursor's
// video. a adds the video and A the playlist, each as items queued from it. Esc asks to go back,
// and the list keys move the cursor. Other keys are the caller's.
func TestDetailKeys(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	open := r.s.detail
	items := queue.OfList(open.list.Tracks, catalog.Origin{Source: accounts.YouTubeKey, Ref: playliststest.LikedRef})

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	cmd, ok := open.key(keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 0}, open.list.Pos)

	for _, key := range []string{keymap.Enter, keymap.Add, keymap.AddAlbum} {
		cmd, ok = open.key(key)
		require.True(t, ok, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	cmd, ok = r.s.Key(keymap.Esc, "")
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.False(t, r.s.Detailed(), "esc closes the detail")

	_, ok = open.key(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}.String())
	assert.False(t, ok, "the playback keys are the caller's")
}

// TestDetailPlayFails covers a play the controller refuses, whose failure the call reports.
func TestDetailPlayFails(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	r.ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errRefused).Once()

	msg, ok := r.s.detail.play()().(calledMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestDetailWaitsForTracks covers playing and adding doing nothing before the tracks load.
func TestDetailWaitsForTracks(t *testing.T) {
	t.Parallel()

	liked := AlbumOf(&playliststest.YouTubePlaylistRows()[0])
	s := newDetail(&liked, &view.Runtime{})

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
	assert.Nil(t, s.addAlbum())
	items, _ := s.openList().Queue(0)
	assert.Empty(t, items)
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail. Enter plays the
// entries that can still play from the one under the cursor, or from the first after it that
// can. An entry that cannot play is not added, and a adds one that can.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	entries := playliststest.LateNightEntries()
	playable, _ := (&openPlaylist{entries: entries}).openList().Queue(0)
	require.Len(t, playable, playliststest.LateNightTracks-2, "both Glory Box entries come from the removed server")

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, playable, 4).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, []queue.Item{entries[5].Item}).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, playable).Return(nil).Once(),
	)

	open := r.s.detail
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

// TestFavoritesPlay covers playing Favorites from its detail. Enter on a track plays its tracks
// that can still play from it. a on a station adds nothing, and a on a track adds it. A adds
// every track that can play. Each names Favorites as where it was queued from.
func TestFavoritesPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	open := r.s.detail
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

// TestEmptyTracks covers the answer that holds no tracks yet, for its playlist and generation.
func TestEmptyTracks(t *testing.T) {
	t.Parallel()

	msg := emptyTracks(accounts.YouTubeKey, playliststest.LikedRef, 7)

	assert.Equal(t, accounts.YouTubeKey, msg.key)
	assert.Equal(t, playliststest.LikedRef, msg.ref)
	assert.Equal(t, uint64(7), msg.gen)
	require.NoError(t, msg.err)
	assert.Nil(t, msg.tracks)
}
