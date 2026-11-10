// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// warmer is a source that found some of its tracks cannot play, as YouTube finds a removed
// video.
type warmer struct {
	// gone holds the Refs of the tracks found unavailable.
	gone map[string]bool
}

// The fake finds tracks unavailable as YouTube does.
var _ source.Warmer = warmer{}

// Warm readies nothing.
func (warmer) Warm(context.Context, string) error {
	return nil
}

// Unavailable reports whether the track was found unavailable.
func (w warmer) Unavailable(ref string) bool {
	return w.gone[ref]
}

// TestAddFromList covers a and A on the list, which add the tracks of the playlist under the
// cursor under the lineup's generation. Each names the playlist as where it was queued from.
// Nothing is added on a row still loading or once the source is gone.
func TestAddFromList(t *testing.T) {
	t.Parallel()

	lister := youtubeLister()
	r := newRig(t, nil, youtubeSource(lister))
	row := playliststest.YouTubePlaylistRows()[1]
	items := queue.OfList(lister.Tracks, catalog.Origin{Source: row.Source, Ref: row.Ref})

	r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

	r.open(t)
	r.s.playlists.Point(1)

	for _, key := range []string{keymap.Add, keymap.AddAlbumShift} {
		cmd, ok := r.s.Key(key, "")
		require.True(t, ok)
		assert.Equal(t, []any{loadedMsg{err: nil, actErr: nil, key: accounts.YouTubeKey, gen: lineupGen}},
			toAny(settle(t, r.s, cmd)))
	}

	assert.Equal(t, []string{row.Ref, row.Ref}, lister.Asked, "a loads the playlist under the cursor")

	r.s.playlists.Clear()
	assert.Nil(t, r.s.withPlaylist(nil), "the cursor is on no loaded playlist")

	r.listed = nil
	assert.Nil(t, r.s.withPlaylist(nil), "the source is gone")
}

// TestLoadFrom covers loading a playlist's tracks for any view. A source with no playlists loads
// nothing. gofi's own playlists load the entries that can still play. Their built-in lists load
// through the source like any other playlist.
func TestLoadFrom(t *testing.T) {
	t.Parallel()

	lister, lib := ownLister(), ownLibrary()
	r := newRig(t, lib, ownSource(lister))

	var acted []queue.Item

	act := func(_ context.Context, items []queue.Item) error {
		acted = items

		return nil
	}

	assert.Nil(t, r.s.LoadFrom(&Source{Key: source.LocalKey, Name: "Local"}, "x", act))

	src := ownSource(lister)
	settle(t, r.s, r.s.LoadFrom(&src, library.Ref(playliststest.LateNightID), act))

	want, _, err := lib.Items(t.Context(), playliststest.LateNightID)
	require.NoError(t, err)
	assert.Equal(t, want, acted)
	assert.Empty(t, lister.Asked, "gofi's own playlist loads from the library")

	lister.Tracks = playliststest.LikedTracks()[:2]
	settle(t, r.s, r.s.LoadFrom(&src, library.FavoritesRef, act))
	assert.Equal(t, []string{library.FavoritesRef}, lister.Asked)
	assert.Equal(t, queue.OfList(lister.Tracks, catalog.Origin{Source: source.PlaylistsKey, Ref: library.FavoritesRef}), acted)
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
	items := queue.OfList(playliststest.LikedTracks()[:1], catalog.Origin{Source: accounts.YouTubeKey, Ref: "PL1"})

	r.ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
	r.ctrl.EXPECT().Add(mock.Anything, []queue.Item(nil)).Return(errRefused).Once()

	require.NoError(t, addAll(t.Context(), r.ctrl, items))
	require.ErrorIs(t, addAll(t.Context(), r.ctrl, nil), errRefused)
}

// TestPlaylistOrigin covers a playlist's videos queued as list items naming the playlist, and
// the playing marker those items give it.
func TestPlaylistOrigin(t *testing.T) {
	t.Parallel()

	row := AlbumOf(&catalog.Playlist{
		Source: accounts.YouTubeKey, Ref: "PL1", Title: "Running", Owner: "nick", Count: 31,
		Duration: playliststest.HMS(1, 58, 44),
	})

	videos := playliststest.LikedTracks()[:2]
	items := queue.OfList(videos, library.OriginOf(&row))
	require.Len(t, items, 2)
	assert.Equal(t, videos[1].Ref, items[1].Ref)
	assert.Equal(t, catalog.Origin{Source: accounts.YouTubeKey, Ref: "PL1"}, items[1].From)
	assert.Equal(t, videos[1].AlbumRef, items[1].AlbumRef)
	assert.True(t, items[0].IsFrom(library.OriginOf(&row)))

	other := items[0]
	other.From.Source = "youtube:6"
	assert.False(t, other.IsFrom(library.OriginOf(&row)), "another account's playlist is not the one playing")
	assert.False(t, (&queue.Item{}).IsFrom(library.OriginOf(&catalog.Album{})), "nothing plays from no playlist")
	assert.Equal(t, playlists.Origin(3), library.OriginOf(&catalog.Album{Source: source.PlaylistsKey, Ref: library.Ref(3)}))
}

// toAny returns the messages as values of any, for comparing them with a literal list.
func toAny[T any](msgs []T) []any {
	all := make([]any, 0, len(msgs))
	for _, msg := range msgs {
		all = append(all, msg)
	}

	return all
}
