// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
)

// TestCreate covers creating playlists:
//   - the name is kept with its words joined.
//   - the times are the library's.
//   - names are unique without case beyond ASCII.
//   - bad names are refused.
func TestCreate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	created, err := lib.Create(ctx, "  Road   Trip ")
	require.NoError(t, err)
	assert.Equal(t, "Road Trip", created.Name)
	assert.Positive(t, created.ID)
	assert.Zero(t, created.Count)
	assert.Equal(t, testNow.Unix(), created.Created.Unix())
	assert.Equal(t, testNow.Unix(), created.Updated.Unix())

	_, err = lib.Create(ctx, "road trip")
	require.ErrorIs(t, err, ErrExists)

	_, err = lib.Create(ctx, "Mötley")
	require.NoError(t, err)

	_, err = lib.Create(ctx, "MÖTLEY")
	require.ErrorIs(t, err, ErrExists, "names differ only in case beyond ASCII too")

	_, err = lib.Create(ctx, "   ")
	require.ErrorIs(t, err, ErrBadName)

	all, err := lib.List(ctx, DefaultSort)
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

// TestCreateKeepsIDs covers a playlist's ID never going to another playlist. A playlist created
// after one is deleted gets a new ID, so a ref to the deleted one finds nothing.
func TestCreateKeepsIDs(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	first, err := lib.Create(ctx, "One")
	require.NoError(t, err)

	_, err = lib.Delete(ctx, first.ID, first.Count)
	require.NoError(t, err)

	second, err := lib.Create(ctx, "One")
	require.NoError(t, err)
	assert.Greater(t, second.ID, first.ID)

	_, err = lib.playlist(ctx, first.ID)
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestRename covers renaming: to a new name, to the same name in another case, onto a name
// another playlist has, from a name nothing has, and to a bad name.
func TestRename(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	_, err := lib.Create(ctx, "Road Trip")
	require.NoError(t, err)
	_, err = lib.Create(ctx, "Gym")
	require.NoError(t, err)

	renamed, err := lib.Rename(ctx, "road trip", "Road Trip 2026")
	require.NoError(t, err)
	assert.Equal(t, "Road Trip 2026", renamed.Name)

	renamed, err = lib.Rename(ctx, "Road Trip 2026", "ROAD TRIP 2026")
	require.NoError(t, err, "a playlist may change only the case of its name")
	assert.Equal(t, "ROAD TRIP 2026", renamed.Name)

	_, err = lib.Rename(ctx, "gym", "road trip 2026")
	require.ErrorIs(t, err, ErrExists)

	_, err = lib.Rename(ctx, "Nothing", "Else")
	require.ErrorIs(t, err, ErrNoPlaylist)

	_, err = lib.Rename(ctx, "Gym", "")
	require.ErrorIs(t, err, ErrBadName)

	found, err := lib.Find(ctx, "Gym")
	require.NoError(t, err)
	assert.Equal(t, "Gym", found.Name)
}

// TestDelete covers deleting a playlist by the ID and count its question showed:
//   - a playlist whose count changed after the question is kept.
//   - it reports the playlist as it was.
//   - its entries go with it.
//   - the other playlists keep theirs.
//   - a playlist gone since the question is not found.
func TestDelete(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	for _, name := range []string{"A", "B"} {
		_, err := lib.Create(ctx, name)
		require.NoError(t, err)
		_, err = lib.Add(ctx, name, []queue.Item{song("One"), song("Two")})
		require.NoError(t, err)
	}

	asked, err := lib.Find(ctx, "a")
	require.NoError(t, err)

	_, err = lib.Add(ctx, "A", []queue.Item{song("Three")})
	require.NoError(t, err)

	_, err = lib.Delete(ctx, asked.ID, asked.Count)
	require.ErrorIs(t, err, ErrChanged, "a playlist that changed after the question is kept")

	asked, err = lib.Find(ctx, "a")
	require.NoError(t, err)

	deleted, err := lib.Delete(ctx, asked.ID, asked.Count)
	require.NoError(t, err)
	assert.Equal(t, "A", deleted.Name)
	assert.Equal(t, 3, deleted.Count)

	var left int
	require.NoError(t, lib.db.Read().QueryRowContext(ctx, `SELECT count(*) FROM playlist_entries`).Scan(&left))
	assert.Equal(t, 2, left, "only B's entries are left")

	_, err = lib.Delete(ctx, asked.ID, asked.Count)
	require.ErrorIs(t, err, ErrNoPlaylist)
}
