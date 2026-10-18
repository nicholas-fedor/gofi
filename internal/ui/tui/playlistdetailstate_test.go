// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
)

// TestPlaylistDetailLoads covers the loader asking for the playlist's own Ref under the context it
// is given, and land keeping only the answer for the open playlist in the latest generation, with
// the entries, favorites and plays it carries.
func TestPlaylistDetailLoads(t *testing.T) {
	t.Parallel()

	liked := boardPlaylistPage().Items[0]
	s := newPlaylistDetail(&liked, mocks.NewMockControls(t), testCall(t))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var asked string

	cmd := s.load(ctx, 2, func(ctx context.Context, ref string) ([]sources.Track, error) {
		asked = ref

		return likedVideos(), ctx.Err()
	})

	msg, ok := cmd().(playlistTracksMsg)
	require.True(t, ok)

	assert.Equal(t, boardLikedRef, asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, boardYouTubeKey, msg.key)
	assert.Equal(t, uint64(2), msg.gen)

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  playlistTracksMsg
		want bool
	}{
		{"older generation", playlistTracksMsg{key: boardYouTubeKey, ref: boardLikedRef, gen: 1}, false},
		{"other playlist", playlistTracksMsg{key: boardYouTubeKey, ref: "PLx", gen: 2}, false},
		{"other source", playlistTracksMsg{key: "navidrome:3", ref: boardLikedRef, gen: 2}, false},
		{"open playlist", playlistTracksMsg{
			key: boardYouTubeKey, ref: boardLikedRef, tracks: likedVideos(), gen: 2,
			entries: []playlists.Entry{{}}, favorites: []favorites.Favorite{{}},
		}, true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, s.land(&tt.msg), tt.name)
	}

	assert.True(t, s.list.Loaded)
	assert.Len(t, s.list.Tracks, boardLikedVideos)
	assert.Len(t, s.entries, 1)
	assert.Len(t, s.favorites, 1)

	s.start(3)

	assert.False(t, s.list.Loaded)
	assert.Nil(t, s.entries, "a new request drops the entries")
	assert.Nil(t, s.favorites)
	assert.Equal(t, uint64(3), s.list.Gen)
}

// TestPlaylistDetailKeys covers the playlist detail's keys: enter plays the playlist from the
// cursor's video, a adds the video and A the playlist, each as items queued from it, esc asks to
// go back, the list keys move the cursor, and other keys are the parent's.
func TestPlaylistDetailKeys(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockControls(t)
	detail := likedMusicDetail(t)
	detail.ctrl, detail.call = ctrl, testCall(t)
	items := playlistQueue(detail.list.Tracks, playback.Origin{Source: boardYouTubeKey, Ref: boardLikedRef})

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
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
	assert.False(t, ok, "the playback keys are the parent's")
}

// TestPlaylistDetailWaitsForTracks covers playing and adding doing nothing before the tracks load.
func TestPlaylistDetailWaitsForTracks(t *testing.T) {
	t.Parallel()

	liked := boardPlaylistPage().Items[0]
	s := newPlaylistDetail(&liked, mocks.NewMockControls(t), testCall(t))

	assert.Nil(t, s.play())
	assert.Nil(t, s.addTrack())
	assert.Nil(t, s.addAlbum())
	assert.Empty(t, s.trackQueue())
}
