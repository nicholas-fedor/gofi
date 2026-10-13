// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/playlists"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// TestStoreChecker covers telling which favorites can still play from the database and the
// local files: a local file and a moved one, a server's album and artist while its account is
// there and after it is removed, the local files' artist, a station while it is there, and once
// it is removed and a later station takes its ID, and a favorite of no kind.
func TestStoreChecker(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	creds := secretstest.NewMemory()
	dir := t.TempDir()

	file := filepath.Join(dir, "a.flac")
	require.NoError(t, os.WriteFile(file, []byte("fLaC"), 0o600))

	kept, err := accounts.Add(ctx, db, creds, &accounts.Account{
		Added: testNow, Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick",
		Server: "navidrome", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, err)

	removed, err := accounts.Add(ctx, db, creds, &accounts.Account{
		Added: testNow, Kind: "jellyfin", Name: "old", URL: "https://jf.example", User: "nick",
		Server: "", Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}, nil)
	require.NoError(t, err)
	require.NoError(t, accounts.Remove(ctx, db, creds, &removed))

	salad, err := stations.Add(ctx, db, "Groove Salad", "https://ice.somafm.com/groovesalad")
	require.NoError(t, err)

	gone, err := stations.Add(ctx, db, "Drone Zone", "https://ice.somafm.com/dronezone")
	require.NoError(t, err)
	require.NoError(t, stations.Remove(ctx, db, "Drone Zone"))

	favs := []Favorite{
		{Kind: KindTrack, Source: "local", Ref: file},
		{Kind: KindTrack, Source: "local", Ref: filepath.Join(dir, "moved.flac")},
		{Kind: KindAlbum, Source: remote.Key(&kept), Ref: "al-1"},
		{Kind: KindArtist, Source: remote.Key(&removed), Ref: "ar-1"},
		{Kind: KindArtist, Source: "local", Ref: "Massive Attack"},
		FromStation(&salad),
		FromStation(&gone),
		{Kind: AnyKind, Source: "local", Ref: "x"},
	}

	// The highest ID is given again, so a later station, added an hour on, takes the removed one's.
	_, err = stations.Add(ctx, db, "Lush", "https://ice.somafm.com/lush")
	require.NoError(t, err)
	exec(t, db, `UPDATE radio_stations SET added = added + 3600 WHERE name = 'Lush'`)

	found, err := NewChecker(db, os.Stat).Check(ctx, favs)
	require.NoError(t, err)
	assert.Equal(t, []playlists.Availability{
		playlists.Available, playlists.Missing, playlists.Available, playlists.SourceGone, playlists.Available,
		playlists.Available, playlists.Missing, playlists.SourceGone,
	}, found)

	lush, err := stations.Find(ctx, db, "Lush")
	require.NoError(t, err)
	assert.Equal(t, gone.ID, lush.ID, "the removed station's ID is given again")

	found, err = NewChecker(db, os.Stat).Check(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

// TestStoreCheckerFails covers a check whose database is closed, which fails.
func TestStoreCheckerFails(t *testing.T) {
	t.Parallel()

	db := newStore(t)
	require.NoError(t, db.Close())

	_, err := NewChecker(db, os.Stat).Check(t.Context(), []Favorite{{Kind: KindTrack, Source: "local", Ref: "/a"}})
	require.Error(t, err)
}
