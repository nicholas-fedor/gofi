// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestList covers listing the playlists by name without case, each with its count and the
// length of its entries whose length is known.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	for _, name := range []string{"beta", "Alpha", "Gamma"} {
		_, err := lib.Create(ctx, name)
		require.NoError(t, err)
	}

	unknown := song("Unknown")
	unknown.Duration = 0

	_, err := lib.Add(ctx, "beta", append(songs("A", "B"), unknown))
	require.NoError(t, err)

	all, err := lib.List(ctx)
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, []string{"Alpha", "beta", "Gamma"}, []string{all[0].Name, all[1].Name, all[2].Name})
	assert.Zero(t, all[0].Count)
	assert.Equal(t, 3, all[1].Count)
	assert.Equal(t, 2*song("A").Duration, all[1].Duration)
}

// TestFind covers finding a playlist by its name in any case, with its words joined, and by
// its ID, and the refusal of a name or ID nothing has.
func TestFind(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)

	created, err := lib.Create(ctx, "Road Trip")
	require.NoError(t, err)

	found, err := lib.Find(ctx, " ROAD  trip ")
	require.NoError(t, err)
	assert.Equal(t, created, found)

	byID, err := lib.Playlist(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created, byID)

	_, err = lib.Find(ctx, "Road")
	require.ErrorIs(t, err, ErrNoPlaylist)

	_, err = lib.Playlist(ctx, created.ID+1)
	require.ErrorIs(t, err, ErrNoPlaylist)
}

// TestCheck covers the library telling which of a set of items can still play, as its checker
// tells it of its entries, and passing on the checker's failure.
func TestCheck(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	lib.UseChecker(gone{titles: map[string]bool{"B": true}, err: nil, short: false})

	found, err := lib.Check(ctx, songs("A", "B"))
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{availability.Available, availability.SourceGone}, found)

	lib.UseChecker(gone{titles: nil, err: errCheck, short: false})

	_, err = lib.Check(ctx, songs("A"))
	require.ErrorIs(t, err, errCheck)
}

// TestReadsFail covers the reads of a closed database, which fail.
func TestReadsFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t)
	require.NoError(t, lib.db.Close())

	_, err := lib.List(ctx)
	require.Error(t, err)

	_, err = lib.Find(ctx, "A")
	require.Error(t, err)

	_, err = lib.Playlist(ctx, 1)
	require.Error(t, err)

	_, err = lib.Create(ctx, "A")
	require.Error(t, err)
}
