// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFindURL covers finding a station by its stream URL. It finds the first station added with
// it. A URL no station has gives an error that leaves the URL out.
func TestFindURL(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	first, err := NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "Groove Salad Again", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)

	found, err := FindURL(ctx, db, "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)
	assert.Equal(t, first, found, "the station added first")

	_, err = FindURL(ctx, db, "https://radio.example/live?token=secret")
	require.ErrorIs(t, err, ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")
}

// TestFindID covers finding a station by its ID, as a play names it:
//   - a station the user keeps.
//   - an ID no station has.
//   - a ref that is no ID.
//   - no database.
func TestFindID(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	added, err := NewLibrary(db).AddStation(ctx, "NTS Radio 1", "https://nts.example/1", Details{})
	require.NoError(t, err)

	found, err := FindID(ctx, db, strconv.FormatInt(added.ID, 10))
	require.NoError(t, err)
	assert.Equal(t, added, found)

	_, err = FindID(ctx, db, "99")
	require.ErrorIs(t, err, ErrGone)

	_, err = FindID(ctx, db, "nts")
	require.ErrorIs(t, err, ErrGone)

	_, err = FindID(ctx, nil, "1")
	require.ErrorIs(t, err, ErrGone, "no database keeps no station")
}
