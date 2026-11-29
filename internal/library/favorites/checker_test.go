// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/availability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
)

// TestStoreChecker covers telling which favorites can still play from the database and the local
// files:
//   - a local file and a moved one.
//   - a server's album and artist while its account is there and after it is removed.
//   - the local files' artist.
//   - a station while it is there and once it is removed.
//   - a favorite of no kind.
func TestStoreChecker(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	creds := secretstest.NewMemory()
	dir := t.TempDir()

	file := filepath.Join(dir, "a.flac")
	require.NoError(t, os.WriteFile(file, []byte("fLaC"), 0o600))

	kept := accountstest.Add(t, db, creds, &accounts.Account{
		Added: testNow, Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick",
		Server: "navidrome", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)

	removed := accountstest.Add(t, db, creds, &accounts.Account{
		Added: testNow, Kind: "jellyfin", Name: "old", URL: "https://jf.example", User: "nick",
		Server: "", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, accounts.Remove(ctx, db, creds, &removed))

	salad, err := stations.NewLibrary(db).AddStation(ctx, "Groove Salad", "https://ice.somafm.com/groovesalad", stations.Details{})
	require.NoError(t, err)

	gone, err := stations.NewLibrary(db).AddStation(ctx, "Drone Zone", "https://ice.somafm.com/dronezone", stations.Details{})
	require.NoError(t, err)
	require.NoError(t, stations.NewLibrary(db).RemoveStation(ctx, "Drone Zone"))

	favs := []Favorite{
		{Kind: KindTrack, Source: "local", Ref: file},
		{Kind: KindTrack, Source: "local", Ref: filepath.Join(dir, "moved.flac")},
		{Kind: KindAlbum, Source: kept.Key(), Ref: "al-1"},
		{Kind: KindArtist, Source: removed.Key(), Ref: "ar-1"},
		{Kind: KindArtist, Source: "local", Ref: "Massive Attack"},
		FromStation(&salad),
		FromStation(&gone),
		{Kind: AnyKind, Source: "local", Ref: "x"},
	}

	// A later station takes an ID of its own, so the removed station's favorite stays missing.
	_, err = stations.NewLibrary(db).AddStation(ctx, "Lush", "https://ice.somafm.com/lush", stations.Details{})
	require.NoError(t, err)

	found, err := NewStoreChecker(db, os.Stat).Check(ctx, favs)
	require.NoError(t, err)
	assert.Equal(t, []availability.Availability{
		availability.Available, availability.Missing, availability.Available, availability.SourceGone, availability.Available,
		availability.Available, availability.Missing, availability.SourceGone,
	}, found)

	found, err = NewStoreChecker(db, os.Stat).Check(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

// TestStoreCheckerFails covers a check whose database is closed, which fails.
func TestStoreCheckerFails(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	require.NoError(t, db.Close())

	_, err := NewStoreChecker(db, os.Stat).Check(t.Context(), []Favorite{{Kind: KindTrack, Source: "local", Ref: "/a"}})
	require.Error(t, err)
}
