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

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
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
// Recently played at row 1, or Late Night at designtest.OwnCursor.
func builtinRig(t *testing.T, row int) *rig {
	t.Helper()

	r, _, _ := ownRig(t)
	r.openAt(t, row)

	return r
}

// soundCloudAvailability reports the preview and the blocked track, as the SoundCloud source's
// listings say of them.
func soundCloudAvailability(_, ref string) media.Availability {
	switch ref {
	case previewRef:
		return media.PreviewOnly
	case blockedRef:
		return media.Unavailable
	default:
		return media.Available
	}
}

// soundCloudDetail returns the detail of a SoundCloud account's Likes, whose first track is a
// preview and whose second is blocked.
func soundCloudDetail(t *testing.T) *detail {
	t.Helper()

	likes := media.Album{Source: designtest.SoundCloudKey, Ref: "likes", Title: "Likes", Artist: "nick"}
	deps := Deps{Gone: soundCloudAvailability, Call: testCall(t)}
	s := newDetail(&likes, &deps)
	s.list.Tracks = []media.Track{
		{
			Source: designtest.SoundCloudKey, Ref: previewRef, Title: "Teaser", Artist: "label",
			Duration: designtest.MinSec(0, 30),
		},
		{
			Source: designtest.SoundCloudKey, Ref: blockedRef, Title: "Locked Away", Artist: "label",
			Duration: designtest.MinSec(4, 0),
		},
		{Source: designtest.SoundCloudKey, Ref: "soundcloud:tracks:1", Title: "Night Drive", Artist: "coastals"},
	}
	s.list.Loaded = true

	return s
}

// TestDetailLoads covers the loader asking for the playlist's own Ref under the context it is
// given, and land keeping only the answer for the open playlist in the latest generation, with
// the entries, favorites and plays it carries.
func TestDetailLoads(t *testing.T) {
	t.Parallel()

	liked := AlbumOf(&designtest.YouTubePlaylistRows()[0])
	s := newDetail(&liked, &Deps{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var asked string

	cmd := s.load(ctx, 2, func(ctx context.Context, ref string) ([]media.Track, error) {
		asked = ref

		return designtest.LikedTracks(), ctx.Err()
	})

	msg, ok := cmd().(tracksMsg)
	require.True(t, ok)

	assert.Equal(t, designtest.LikedRef, asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, designtest.YouTubeKey, msg.key)
	assert.Equal(t, uint64(2), msg.gen)

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  tracksMsg
		want bool
	}{
		{"older generation", tracksMsg{key: designtest.YouTubeKey, ref: designtest.LikedRef, gen: 1}, false},
		{"other playlist", tracksMsg{key: designtest.YouTubeKey, ref: "PLx", gen: 2}, false},
		{"other source", tracksMsg{key: "subsonic:3", ref: designtest.LikedRef, gen: 2}, false},
		{"open playlist", tracksMsg{
			key: designtest.YouTubeKey, ref: designtest.LikedRef, tracks: designtest.LikedTracks(), gen: 2,
			entries: []playlists.Entry{{}}, favorites: []favorites.Favorite{{}},
		}, true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, s.land(&tt.msg), tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, designtest.LikedVideos)
	assert.Len(t, s.entries, 1)
	assert.Len(t, s.favorites, 1)

	s.start(3)

	assert.False(t, s.list.Loaded)
	assert.Nil(t, s.entries, "a new request drops the entries")
	assert.Nil(t, s.favorites)
	assert.Equal(t, uint64(3), s.list.Gen)
}

// TestDetailKeys covers the playlist detail's keys: enter plays the playlist from the cursor's
// video, a adds the video and A the playlist, each as items queued from it, esc asks to go back,
// the list keys move the cursor, and other keys are the caller's.
func TestDetailKeys(t *testing.T) {
	t.Parallel()

	r := likedRig(t)
	detail := r.s.detail
	items := playback.ListQueue(detail.list.Tracks, media.Origin{Source: designtest.YouTubeKey, Ref: designtest.LikedRef})

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	cmd, ok := detail.key(keymap.Down)
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, paging.Position{Cursor: 1, Offset: 0}, detail.list.Pos)

	for _, key := range []string{keymap.Enter, keymap.Add, keymap.AddAlbum} {
		cmd, ok = detail.key(key)
		require.True(t, ok, key)
		require.NotNil(t, cmd, key)
		assert.Nil(t, cmd(), key)
	}

	cmd, ok = detail.key(keymap.Esc)
	require.True(t, ok)
	assert.Equal(t, albumdetail.BackMsg{}, cmd())

	_, ok = detail.key(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}.String())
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

	liked := AlbumOf(&designtest.YouTubePlaylistRows()[0])
	s := newDetail(&liked, &Deps{})

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
	assert.Nil(t, s.addAlbum())
	assert.Empty(t, s.trackQueue())
}

// TestOwnPlaylistPlay covers playing one of gofi's own playlists from its detail: enter plays the
// entries that can still play from the one under the cursor, or from the first after it that
// can, an entry that cannot play is not added, and a adds one that can.
func TestOwnPlaylistPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, designtest.OwnCursor)
	entries := designtest.LateNightEntries()
	playable, _ := (&detail{entries: entries}).queueFrom(0)
	require.Len(t, playable, designtest.LateNightTracks-2, "both Glory Box entries come from the removed server")

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, playable, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, playable, 4).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, []playback.Item{entries[5].Item}).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, playable).Return(nil).Once(),
	)

	detail := r.s.detail
	assert.Nil(t, detail.play()())

	detail.list.Pos.Cursor = 4
	assert.Nil(t, detail.play()(), "the first entry after Glory Box plays")
	assert.Nil(t, detail.addTrack(), "an entry whose source is gone is not added")

	detail.list.Pos.Cursor = 5
	assert.Nil(t, detail.addTrack()())
	assert.Nil(t, detail.addAlbum()())

	detail.entries = []playlists.Entry{}

	items, start := detail.queueFrom(0)
	assert.Empty(t, items)
	assert.Equal(t, 0, start, "an empty playlist plays nothing")
}

// TestFavoritesPlay covers playing Favorites from its detail: enter on a track plays its tracks
// that can still play from it, a on a station adds nothing, a on a track adds it, and A adds every
// track that can play, each naming Favorites as where it was queued from.
func TestFavoritesPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, 0)
	detail := r.s.detail
	queued, _ := detail.queueFrom(0)
	first, ok := detail.builtinItem(0)
	require.True(t, ok)

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, queued, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, []playback.Item{first}).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, queued).Return(nil).Once(),
	)

	assert.Nil(t, detail.play()())
	assert.Nil(t, detail.addTrack()())
	assert.Nil(t, detail.addAlbum()())

	detail.list.Pos.Cursor = 3
	assert.Nil(t, detail.addTrack(), "a station goes in no queue as a track")
	assert.Equal(t, queued, detail.queue())
}

// TestSoundCloudDetail covers a SoundCloud playlist's tracks that do not play in full: enter and
// a on them play and queue nothing, and playing the playlist leaves them out.
func TestSoundCloudDetail(t *testing.T) {
	t.Parallel()

	detail := soundCloudDetail(t)

	assert.True(t, detail.heldBack())
	assert.Nil(t, detail.play(), "enter on a preview plays nothing")
	assert.Nil(t, detail.addTrack(), "a on a preview queues nothing")

	items := detail.queue()
	require.Len(t, items, 1, "playing the playlist leaves the held-back tracks out")
	assert.Equal(t, "soundcloud:tracks:1", items[0].Ref)

	detail.list.Tracks = detail.list.Tracks[:2]
	assert.Nil(t, detail.addAlbum(), "no track can play")

	detail.list.Pos.Cursor = 1
	assert.True(t, detail.heldBack())
	assert.Nil(t, detail.play(), "no track from the cursor on can play")
}

// TestEmptyTracks covers the answer that holds no tracks yet, for its playlist and generation.
func TestEmptyTracks(t *testing.T) {
	t.Parallel()

	msg := emptyTracks(designtest.YouTubeKey, designtest.LikedRef, 7)

	assert.Equal(t, designtest.YouTubeKey, msg.key)
	assert.Equal(t, designtest.LikedRef, msg.ref)
	assert.Equal(t, uint64(7), msg.gen)
	require.NoError(t, msg.err)
	assert.Nil(t, msg.tracks)
}
