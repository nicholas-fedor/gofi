// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// warmLister is a source's playlists whose source found some tracks cannot play, as YouTube
// finds a removed video.
type warmLister struct {
	// PlaylistLister serves the playlists and their tracks.
	*designtest.PlaylistLister

	// gone holds the Refs of the tracks found unavailable.
	gone map[string]bool
}

// The fake finds tracks unavailable as YouTube does.
var _ sources.Warmer = warmLister{}

// Warm readies nothing.
func (warmLister) Warm(context.Context, string) error {
	return nil
}

// Unavailable reports whether the track was found unavailable.
func (l warmLister) Unavailable(ref string) bool {
	return l.gone[ref]
}

// TestAddFromList covers a and A on the list, which add the tracks of the playlist under the
// cursor, each naming the playlist as where it was queued from, under the source set's
// generation, and nothing on a row still loading or once the source is gone.
func TestAddFromList(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	row := designtest.YouTubePlaylistRows()[1]
	items := queueOf(lister.Tracks, media.Origin{Source: row.Source, Ref: row.Ref})

	r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

	r.open(t)
	r.s.list.Cursor = 1

	for _, key := range []string{keymap.Add, keymap.AddAlbumShift} {
		cmd, ok := r.s.Key(key)
		require.True(t, ok)
		assert.Equal(t, []any{loadedMsg{err: nil, actErr: nil, key: designtest.YouTubeKey, gen: lineupGen}},
			toAny(settle(t, r.s, cmd)))
	}

	assert.Equal(t, []string{row.Ref, row.Ref}, lister.Asked, "a loads the playlist under the cursor")

	r.s.list.Cursor = 40
	assert.Nil(t, r.s.withPlaylist(nil), "the cursor is on no loaded playlist")

	r.listed = nil
	assert.Nil(t, r.s.withPlaylist(nil), "the source is gone")
}

// TestLoadFrom covers loading a playlist's tracks for any view: a source with no playlists loads
// nothing, gofi's own playlists load the entries that can still play, and their built-in lists
// load through the source like any other playlist.
func TestLoadFrom(t *testing.T) {
	t.Parallel()

	lister, lib := ownLister(), ownLibrary()
	r := newRig(t, lib, ownSource(lister))

	var acted []playback.Item

	act := func(_ context.Context, items []playback.Item) error {
		acted = items

		return nil
	}

	assert.Nil(t, r.s.LoadFrom(&Source{Key: sources.LocalKey, Name: "Local"}, "x", act))

	src := ownSource(lister)
	settle(t, r.s, r.s.LoadFrom(&src, gofi.Ref(designtest.LateNightID), act))

	want, _, err := lib.Items(t.Context(), designtest.LateNightID)
	require.NoError(t, err)
	assert.Equal(t, want, acted)
	assert.Empty(t, lister.Asked, "gofi's own playlist loads from the library")

	lister.Tracks = designtest.LikedTracks()[:2]
	settle(t, r.s, r.s.LoadFrom(&src, gofi.FavoritesRef, act))
	assert.Equal(t, []string{gofi.FavoritesRef}, lister.Asked)
	assert.Equal(t, queueOf(lister.Tracks, media.Origin{Source: sources.PlaylistsKey, Ref: gofi.FavoritesRef}), acted)
}

// TestItemsOf covers the failures to load a playlist's items, a Ref that names no playlist of
// gofi's own, a library that fails and a source that fails, and a source's tracks found
// unavailable, which are left out.
func TestItemsOf(t *testing.T) {
	t.Parallel()

	lister, lib := youtubeLister(), ownLibrary()
	own := media.Origin{Source: sources.PlaylistsKey, Ref: gofi.Ref(designtest.LateNightID)}

	_, err := itemsOf(t.Context(), lister, lib, media.Origin{Source: sources.PlaylistsKey, Ref: "nope"})
	require.Error(t, err, "the Ref names no playlist")

	lib.Err = errRefused
	_, err = itemsOf(t.Context(), lister, lib, own)
	require.ErrorIs(t, err, errRefused)

	lister.Err = errRefused
	_, err = itemsOf(t.Context(), lister, nil, media.Origin{Source: designtest.YouTubeKey, Ref: designtest.LikedRef})
	require.ErrorIs(t, err, errRefused)

	lister.Err = nil
	tracks := designtest.LikedTracks()[:3]
	lister.Tracks = tracks
	warm := warmLister{PlaylistLister: lister, gone: map[string]bool{tracks[1].Ref: true}}
	from := media.Origin{Source: designtest.YouTubeKey, Ref: designtest.LikedRef}

	items, err := itemsOf(t.Context(), warm, nil, from)
	require.NoError(t, err)
	require.Len(t, items, 2, "the video found unavailable is left out")
	assert.Equal(t, []string{tracks[0].Ref, tracks[2].Ref}, []string{items[0].Ref, items[1].Ref})
}

// TestOwn covers gofi's own playlists found for their source alone, and none while gofi keeps
// none.
func TestOwn(t *testing.T) {
	t.Parallel()

	gofiSource, youtube := ownSource(ownLister()), youtubeSource(youtubeLister())

	r := newRig(t, ownLibrary())
	assert.NotNil(t, r.s.own(&gofiSource))
	assert.Nil(t, r.s.own(&youtube))

	assert.Nil(t, newRig(t, nil).s.own(&gofiSource), "gofi keeps no playlists")
}

// TestAddAll covers adding items to the queue, and the controller's refusal, wrapped.
func TestAddAll(t *testing.T) {
	t.Parallel()

	r := newRig(t, nil)
	items := queueOf(designtest.LikedTracks()[:1], media.Origin{Source: designtest.YouTubeKey, Ref: "PL1"})

	r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
	r.ctrl.EXPECT().Add(mock.Anything, []playback.Item(nil)).Return(errRefused).Once()

	require.NoError(t, addAll(t.Context(), r.ctrl, items))
	require.ErrorIs(t, addAll(t.Context(), r.ctrl, nil), errRefused)
}

// TestQueueOf covers the queue items of a playlist's videos, which keep their own albums and name
// the playlist as where they were queued from, and the playing marker those items give it.
func TestQueueOf(t *testing.T) {
	t.Parallel()

	row := AlbumOf(&sources.Playlist{
		Source: designtest.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: designtest.HMS(1, 58, 44),
	})

	videos := designtest.LikedTracks()[:2]
	items := queueOf(videos, originOf(&row))
	require.Len(t, items, 2)
	assert.Equal(t, videos[1].Ref, items[1].Ref)
	assert.Equal(t, media.Origin{Source: designtest.YouTubeKey, Ref: "PL1"}, items[1].From)
	assert.Equal(t, videos[1].AlbumRef, items[1].AlbumRef)
	assert.True(t, playsFrom(&items[0], &row))

	other := items[0]
	other.From.Source = "youtube:6"
	assert.False(t, playsFrom(&other, &row), "another account's playlist is not the one playing")
	assert.False(t, playsFrom(&playback.Item{}, &sources.Album{}), "nothing plays from no playlist")
	assert.Equal(t, playlists.Origin(3), originOf(&sources.Album{Source: sources.PlaylistsKey, Ref: gofi.Ref(3)}))
}

// toAny returns the messages as values of any, for comparing them with a literal list.
func toAny[T any](msgs []T) []any {
	all := make([]any, 0, len(msgs))
	for _, msg := range msgs {
		all = append(all, msg)
	}

	return all
}
