// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
)

// TestToggle covers the favorite key's change, which goes by what the favorites say at the press:
//   - a row that is no favorite is marked.
//   - a row that is a favorite is unmarked.
//   - a library that cannot read fails.
func TestToggle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	lib := testLibrary(t, queuetest.Empty)

	angel := song("Angel")
	fav, err := fromItem(&angel, KindTrack)
	require.NoError(t, err)

	now, err := lib.Toggle(ctx, []Favorite{fav})
	require.NoError(t, err)
	assert.True(t, now)

	found, err := lib.Is(ctx, []Key{fav.Key()})
	require.NoError(t, err)
	assert.True(t, found[fav.Key()])

	now, err = lib.Toggle(ctx, []Favorite{fav})
	require.NoError(t, err)
	assert.False(t, now)

	found, err = lib.Is(ctx, []Key{fav.Key()})
	require.NoError(t, err)
	assert.False(t, found[fav.Key()])

	require.NoError(t, lib.db.Close())

	_, err = lib.Toggle(ctx, []Favorite{fav})
	require.Error(t, err)
}

// TestToggleSeveral covers a press on several rows, which goes by what the favorites say at the
// press:
//   - rows that are not all favorites are all marked, and those marked before keep their mark.
//   - rows that are all favorites are all unmarked.
//   - each call tells of its change once, and one that cannot be a favorite changes nothing.
//   - a library that cannot read fails.
func TestToggleSeveral(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	told := 0
	lib := testLibrary(t, queuetest.Empty)
	lib.OnChange(func() { told++ })

	favs := make([]Favorite, 0, 3)

	for _, title := range []string{"Angel", "Teardrop", "Inertia Creeps"} {
		item := song(title)
		fav, err := fromItem(&item, KindTrack)
		require.NoError(t, err)

		favs = append(favs, fav)
	}

	_, err := lib.Toggle(ctx, favs[1:2])
	require.NoError(t, err)

	told = 0

	marked, err := lib.Toggle(ctx, favs)
	require.NoError(t, err)
	assert.True(t, marked, "rows not all favorites are marked")
	assert.Equal(t, 1, told)

	keys := []Key{favs[0].Key(), favs[1].Key(), favs[2].Key()}
	found, err := lib.Is(ctx, keys)
	require.NoError(t, err)
	assert.Equal(t, map[Key]bool{keys[0]: true, keys[1]: true, keys[2]: true}, found)

	marked, err = lib.Toggle(ctx, favs)
	require.NoError(t, err)
	assert.False(t, marked, "rows all favorites are unmarked")
	assert.Equal(t, 2, told)

	found, err = lib.Is(ctx, keys)
	require.NoError(t, err)
	assert.Empty(t, found)

	bad := append([]Favorite{}, favs...)
	bad[2].Ref = ""

	_, err = lib.Toggle(ctx, bad)
	require.Error(t, err)
	assert.Equal(t, 2, told, "a refused row changes nothing")

	found, err = lib.Is(ctx, keys[:2])
	require.NoError(t, err)
	assert.Empty(t, found)

	require.NoError(t, lib.db.Close())

	_, err = lib.Toggle(ctx, favs)
	require.Error(t, err)
}
