// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestMain runs the tests with the home and XDG directories in a temporary directory, so the
// playlists the library reads from ~ never touch the user's own.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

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

	groove, err := NewLibrary(db).AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", Details{})
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", groove.Name, "names are trimmed")

	_, err = NewLibrary(db).AddStation(ctx, "drone zone", "https://ice.somafm.com/dronezone-128-mp3", Details{})
	require.NoError(t, err)

	found, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, groove, found)

	all, err := List(ctx, db)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "drone zone", all[0].Name, "listed by name, ignoring case")

	require.NoError(t, NewLibrary(db).RemoveStation(ctx, "Groove Salad"))

	_, err = Find(ctx, db, "Groove Salad")
	require.ErrorIs(t, err, ErrNoStation)
	require.ErrorIs(t, NewLibrary(db).RemoveStation(ctx, "Groove Salad"), ErrNoStation)
}

// TestAddRefusals covers a duplicate name, empty and overlong names, bad URLs, and a closed
// database.
func TestAddRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "a", "http://radio.example/a", Details{})
	require.NoError(t, err)

	_, err = NewLibrary(db).AddStation(ctx, "a", "http://radio.example/b", Details{})
	require.ErrorIs(t, err, ErrExists)

	for _, name := range []string{
		"", "  ", strings.Repeat("x", maxName+1), strings.Repeat("é", maxName+1), "Radio\x1b]52;c;x\a",
		"FM\u202egnp", "caf\xe9",
	} {
		_, err = NewLibrary(db).AddStation(ctx, name, "http://radio.example/c", Details{})
		require.ErrorIs(t, err, ErrBadName)
	}

	// The limit counts characters, so a name of maxName two-byte characters fits.
	_, err = NewLibrary(db).AddStation(ctx, strings.Repeat("é", maxName), "http://radio.example/d", Details{})
	require.NoError(t, err)

	for _, bad := range []string{"radio.example/a", "rtsp://radio.example/a", "http://"} {
		_, err = NewLibrary(db).AddStation(ctx, "b", bad, Details{})
		require.ErrorIs(t, err, ErrBadURL, bad)
	}

	require.NoError(t, db.Close())

	_, err = NewLibrary(db).AddStation(ctx, "c", "http://radio.example/c", Details{})
	require.Error(t, err)

	_, err = List(ctx, db)
	require.Error(t, err)
	require.Error(t, NewLibrary(db).RemoveStation(ctx, "a"))
}

// TestStationDetails covers the details the user gives being trimmed, the country code put in
// upper case, and both reading back through Find and List, while a station added without
// details reads with every detail unknown.
func TestStationDetails(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	fip, err := NewLibrary(db).AddStation(ctx, "FIP", "https://fip.example/stream.mp3", Details{Genre: " Jazz / eclectic ", Country: " fr "})
	require.NoError(t, err)
	assert.Equal(t, "Jazz / eclectic", fip.Genre)
	assert.Equal(t, "FR", fip.Country)

	found, err := Find(ctx, db, "FIP")
	require.NoError(t, err)
	assert.Equal(t, fip, found)

	plain, err := NewLibrary(db).AddStation(ctx, "dublab", "https://dublab.example/live", Details{})
	require.NoError(t, err)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []Station{plain, fip}, all, "listed by name, ignoring case")
	assert.Equal(t, Station{
		Added: plain.Added, Name: "dublab", URL: "https://dublab.example/live", Genre: "", Codec: "", Country: "",
		Description: "", ID: plain.ID, Kbps: 0, Variable: false,
	}, plain)
}

// TestAddDetailRefusals covers an overlong genre and country codes that are not two letters.
func TestAddDetailRefusals(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	_, err := NewLibrary(db).AddStation(ctx, "a", "http://radio.example/a", Details{Genre: strings.Repeat("x", maxName+1)})
	require.ErrorIs(t, err, ErrBadGenre)

	for _, country := range []string{"USA", "U", "1A", "Ü1", "u s"} {
		_, err = NewLibrary(db).AddStation(ctx, "a", "http://radio.example/a", Details{Country: country})
		require.ErrorIs(t, err, ErrBadCountry, country)
	}

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing refused is added")
}
