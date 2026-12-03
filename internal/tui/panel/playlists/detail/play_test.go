// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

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
	assert.Nil(t, s.EnqueueTrack(view.AddToQueue))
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
	assert.Nil(t, open.EnqueueTrack(view.AddToQueue), "an entry whose source is gone is not added")

	open.list.Pos.Cursor = 5
	assert.Nil(t, open.EnqueueTrack(view.AddToQueue)())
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
	assert.Nil(t, open.EnqueueTrack(view.AddToQueue)())
	assert.Nil(t, open.addAlbum()())

	open.list.Pos.Cursor = 3
	assert.Nil(t, open.EnqueueTrack(view.AddToQueue), "a station goes in no queue as a track")
	assert.Equal(t, queued, open.queue())
}

// TestSoundCloudDetail covers a SoundCloud playlist's tracks that do not play in full: enter and
// a on them play and queue nothing, and playing the playlist leaves them out.
func TestSoundCloudDetail(t *testing.T) {
	t.Parallel()

	open := soundCloudDetail(t)

	assert.True(t, open.heldBack())
	assert.Nil(t, open.play(), "enter on a preview plays nothing")
	assert.Nil(t, open.EnqueueTrack(view.AddToQueue), "a on a preview queues nothing")

	items := open.queue()
	require.Len(t, items, 1, "playing the playlist leaves the held-back tracks out")
	assert.Equal(t, "soundcloud:tracks:1", items[0].Ref)

	open.list.Tracks = open.list.Tracks[:2]
	assert.Nil(t, open.addAlbum(), "no track can play")

	open.list.Pos.Cursor = 1
	assert.True(t, open.heldBack())
	assert.Nil(t, open.play(), "no track from the cursor on can play")
}

// TestPickedPlay covers enter, a and Play next on the entries the user picked in one of the user's
// playlists: they queue alone, in the playlist's order, leaving out an entry whose source is gone.
func TestPickedPlay(t *testing.T) {
	t.Parallel()

	r := builtinRig(t, playliststest.OwnCursor)
	r.d.list.SelectAt(4)
	r.d.list.SelectAt(2)

	want := r.d.itemsAt([]int{2, 4})
	require.NotEmpty(t, want)

	r.ctrl.EXPECT().Play(mock.Anything, want, 0).Return(nil).Once()
	r.ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()
	r.ctrl.EXPECT().PlayNext(mock.Anything, want).Return(nil).Once()

	assert.Empty(t, settled(t, r.d.play()))
	assert.Empty(t, settled(t, r.d.EnqueueTrack(view.AddToQueue)))
	assert.Empty(t, settled(t, r.d.EnqueueTrack(view.PlayNext)))
}
