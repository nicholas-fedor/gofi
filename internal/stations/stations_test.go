// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// openStore opens a fresh database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// TestStationLifecycle covers adding, finding, listing and removing stations.
func TestStationLifecycle(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	groove, err := Add(ctx, db, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", groove.Name, "names are trimmed")

	_, err = Add(ctx, db, "drone zone", "https://ice.somafm.com/dronezone-128-mp3")
	require.NoError(t, err)

	found, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, groove, found)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "drone zone", all[0].Name, "listed by name, ignoring case")

	require.NoError(t, Remove(ctx, db, "Groove Salad"))

	_, err = Find(ctx, db, "Groove Salad")
	require.ErrorIs(t, err, ErrNoStation)
	require.ErrorIs(t, Remove(ctx, db, "Groove Salad"), ErrNoStation)
}

// TestAddRefusals covers a duplicate name, empty and overlong names, bad URLs, and a closed
// database.
func TestAddRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := Add(ctx, db, "a", "http://radio.example/a")
	require.NoError(t, err)

	_, err = Add(ctx, db, "a", "http://radio.example/b")
	require.ErrorIs(t, err, ErrExists)

	for _, name := range []string{"", "  ", strings.Repeat("x", maxName+1)} {
		_, err = Add(ctx, db, name, "http://radio.example/c")
		require.ErrorIs(t, err, ErrBadName)
	}

	for _, bad := range []string{"radio.example/a", "rtsp://radio.example/a", "http://"} {
		_, err = Add(ctx, db, "b", bad)
		require.ErrorIs(t, err, ErrBadURL, bad)
	}

	require.NoError(t, db.Close())

	_, err = Add(ctx, db, "c", "http://radio.example/c")
	require.Error(t, err)

	_, err = List(ctx, db)
	require.Error(t, err)
	require.Error(t, Remove(ctx, db, "a"))
}
