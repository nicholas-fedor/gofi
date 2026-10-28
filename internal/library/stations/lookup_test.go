// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestFindURL covers finding a station by its stream URL: the first station added with it,
// and a URL no station has, whose error leaves the URL out.
func TestFindURL(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	first, err := Add(ctx, db, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	_, err = Add(ctx, db, "Groove Salad Again", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	found, err := FindURL(ctx, db, "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)
	assert.Equal(t, first, found, "the station added first")

	_, err = FindURL(ctx, db, "https://radio.example/live?token=secret")
	require.ErrorIs(t, err, ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")
}

// TestFindID covers finding a station by its ID, as a play names it: a station the user keeps,
// an ID no station has, a ref that is no ID, and no database.
func TestFindID(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	added, err := Add(ctx, db, "NTS Radio 1", "https://nts.example/1")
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

// addingStations adds stations to a database, as the stations library does, or fails with err.
type addingStations struct {
	// db is the database.
	db *store.Store
	// err is what each add fails with, or nil.
	err error
}

// AddStation adds the station, or fails with err.
func (a addingStations) AddStation(ctx context.Context, name, rawURL string, _ Details) (Station, error) {
	if a.err != nil {
		return Station{}, a.err
	}

	return Add(ctx, a.db, name, rawURL)
}

// TestKeep covers keeping a station found in a directory: one the user added already is found,
// one they did not is added and found, nothing to add it with is ErrNoAdder, and an add that
// fails says so.
func TestKeep(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	kept, err := Add(ctx, db, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	var none Details
	found, err := Keep(ctx, db, nil, &Entry{Name: "Groove Salad", URL: kept.URL}, none)
	require.NoError(t, err)
	assert.Equal(t, kept, found)

	entry := Entry{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"}

	_, err = Keep(ctx, db, nil, &entry, none)
	require.ErrorIs(t, err, ErrNoAdder)

	_, err = Keep(ctx, db, addingStations{db: db, err: errFavorites}.AddStation, &entry, none)
	require.ErrorIs(t, err, errFavorites)

	added, err := Keep(ctx, db, addingStations{db: db, err: nil}.AddStation, &entry, none)
	require.NoError(t, err)
	assert.Equal(t, entry.URL, added.URL)
	assert.Equal(t, entry.Name, added.Name)
}
