// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
)

// TestLibraryAdminStations covers changing a station, removing it, and the refusals the
// stations make, through the admin of the running gofi.
func TestLibraryAdminStations(t *testing.T) {
	t.Parallel()

	admin, db, _ := setupFixture(t)
	ctx := t.Context()

	require.NoError(t, admin.AddStation(ctx, "NTS 1", "https://stream-relay-geo.ntslive.net/stream",
		stations.Details{}))
	require.NoError(t, admin.UpdateStation(ctx, "NTS 1", stations.Change{
		Name: "NTS Radio 1", URL: "https://stream-relay-geo.ntslive.net/stream", Genre: "Eclectic", Country: "gb",
	}))

	changed, err := stations.Find(ctx, db, "NTS Radio 1")
	require.NoError(t, err)
	assert.Equal(t, "GB", changed.Country)

	require.ErrorIs(t, admin.UpdateStation(ctx, "NTS 1", stations.Change{Name: "x", URL: "https://x.example"}),
		stations.ErrNoStation)
	require.NoError(t, admin.RemoveStation(ctx, "NTS Radio 1"))
	require.ErrorIs(t, admin.RemoveStation(ctx, "NTS Radio 1"), stations.ErrNoStation)
}

// TestLibraryAdminImport covers reading a playlist named under ~, as the Import dialog takes it,
// adding its stations with the ones whose names a station has left out, a missing file, and a
// read after its context ended.
func TestLibraryAdminImport(t *testing.T) {
	t.Parallel()

	admin, _, _ := setupFixture(t)
	ctx := t.Context()

	// The playlist sits in the test home, so a ~ path names it. Each test gets its own.
	name := "stations-" + t.Name() + ".m3u"
	path := filepath.Join(xdg.Home, name)
	playlist := "#EXTM3U\n#EXTINF:-1,FIP\nhttps://icecast.radiofrance.fr/fip-hifi.aac\n" +
		"#EXTINF:-1,KEXP 90.3\nhttps://kexp.streamguys1.com/kexp160.aac\n"

	require.NoError(t, os.WriteFile(path, []byte(playlist), 0o600))
	t.Cleanup(func() { _ = os.Remove(path) })

	found, err := admin.ReadPlaylist(ctx, " ~/"+name+" ")
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, stations.Entry{Name: "FIP", URL: "https://icecast.radiofrance.fr/fip-hifi.aac"}, found[0])

	require.NoError(t, admin.AddStation(ctx, "FIP", "https://fip.example/other", stations.Details{}))

	tally, err := admin.ImportStations(ctx, found)
	require.NoError(t, err)
	assert.Equal(t, stations.Tally{Added: 1, Skipped: 1}, tally)

	_, err = admin.ReadPlaylist(ctx, "~/missing-"+name)
	require.ErrorIs(t, err, fs.ErrNotExist)

	_, err = admin.ReadPlaylist(ctx, "")
	require.Error(t, err)

	done, cancel := context.WithCancel(ctx)
	cancel()

	_, err = admin.ReadPlaylist(done, "~/"+name)
	require.ErrorIs(t, err, context.Canceled)
}
