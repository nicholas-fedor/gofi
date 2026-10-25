// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package gofi

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// goneTitles answers that the items with the titles it holds cannot play, as their source is
// gone.
type goneTitles map[string]bool

// Check marks the items whose titles g holds as gone.
//
// Parameters:
//   - _: the context.
//   - items: the items.
//
// Returns:
//   - []playlists.Availability: one per item.
//   - error: always nil.
func (g goneTitles) Check(_ context.Context, items []playback.Item) ([]playlists.Availability, error) {
	found := make([]playlists.Availability, 0, len(items))

	for i := range items {
		if g[items[i].Title] {
			found = append(found, playlists.SourceGone)
		} else {
			found = append(found, playlists.Available)
		}
	}

	return found, nil
}

// songItem returns a song's queue item on a server, on its second disc.
//
// Parameters:
//   - title: the title, which the ref follows.
//
// Returns:
//   - playback.Item: the item.
func songItem(title string) playback.Item {
	return playback.Item{
		Source: "navidrome:3", Ref: "tr-" + title, Title: title, Artist: "Portishead", Album: "Dummy",
		AlbumRef: "al-9", Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 320},
		Gain: media.NewGain(new(-4.0), nil, nil, nil), Year: 1994, Disc: 2, Number: 4, TrackCount: 11,
		Duration: 4 * time.Minute,
	}
}

// sourceOf returns a source of a fresh database with playlists named by names, in that order,
// each holding the songs A, B and C, of which B's source is gone.
//
// Parameters:
//   - t: the test.
//   - names: the playlists' names.
//
// Returns:
//   - *Source: the source.
//   - *playlists.Library: its library.
func sourceOf(t *testing.T, names ...string) (*Source, *playlists.Library) {
	t.Helper()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	lib := playlists.NewLibrary(db)
	lib.UseChecker(goneTitles{"B": true})

	for _, name := range names {
		_, err = lib.Create(ctx, name)
		require.NoError(t, err)
		_, err = lib.Add(ctx, name, []playback.Item{songItem("A"), songItem("B"), songItem("C")})
		require.NoError(t, err)
	}

	return NewSource(lib), lib
}

// TestPlaylists covers listing the playlists by name in pages: each is owned by gofi, under the
// source's name and its ref, with its count and length from all its entries, and the total is
// every playlist.
func TestPlaylists(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src, lib := sourceOf(t, "Gym", "chill", "Road Trip")

	all, err := src.Playlists(ctx, media.ListQuery{Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, 3, all.Total)
	require.Len(t, all.Items, 3)

	chill, err := lib.Find(ctx, "chill")
	require.NoError(t, err)
	assert.Equal(t, media.Playlist{
		Source: sources.PlaylistsKey, Ref: Ref(chill.ID), Title: "chill", Owner: Owner, Count: 3, Duration: 12 * time.Minute,
	}, all.Items[0])

	page, err := src.Playlists(ctx, media.ListQuery{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total)
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Gym", page.Items[0].Title)

	past, err := src.Playlists(ctx, media.ListQuery{Offset: 5, Limit: 2})
	require.NoError(t, err)
	assert.Empty(t, past.Items)
}

// TestPlaylistTracks covers a playlist's tracks: each under its own source and ref with the
// metadata it was added with, in playlist order, the entry whose source is gone left out, and a
// ref that is no playlist's refused.
func TestPlaylistTracks(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src, lib := sourceOf(t, "Mix")

	mix, err := lib.Find(ctx, "Mix")
	require.NoError(t, err)

	tracks, err := src.PlaylistTracks(ctx, Ref(mix.ID))
	require.NoError(t, err)
	require.Len(t, tracks, 2)
	assert.Equal(t, "A", tracks[0].Title)
	assert.Equal(t, "C", tracks[1].Title)

	want := songItem("A")
	assert.Equal(t, want.Source, tracks[0].Source, "the track plays under its own source")
	assert.Equal(t, want.Ref, tracks[0].Ref)
	assert.Equal(t, want.Gain, tracks[0].Gain)
	assert.Equal(t, want.Disc, playback.ItemOf(tracks[0]).Disc)

	_, err = src.PlaylistTracks(ctx, "nope")
	require.ErrorIs(t, err, ErrBadRef)

	_, err = src.PlaylistTracks(ctx, Ref(mix.ID+1))
	require.ErrorIs(t, err, playlists.ErrNoPlaylist)
}

// TestOpen covers the source refusing to open anything, since every entry plays under its own
// source.
func TestOpen(t *testing.T) {
	t.Parallel()

	stream, err := (&Source{lib: nil}).Open(t.Context(), "1")
	require.ErrorIs(t, err, ErrNotPlayable)
	assert.Nil(t, stream)
}

// TestRefs covers a playlist's ref and reading its ID back, and the refs that are no
// playlist's.
func TestRefs(t *testing.T) {
	t.Parallel()

	id, err := ParseRef(Ref(42))
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)

	for _, ref := range []string{"", "0", "-3", "x"} {
		_, err = ParseRef(ref)
		require.ErrorIs(t, err, ErrBadRef, ref)
	}
}

// TestPlaylistsFail covers a listing of a closed database, which fails.
func TestPlaylistsFail(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_, err = NewSource(playlists.NewLibrary(db)).Playlists(t.Context(), media.ListQuery{Offset: 0, Limit: 1})
	require.Error(t, err)
}
