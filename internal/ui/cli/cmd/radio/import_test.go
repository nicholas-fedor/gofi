// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	radioflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/radio"
)

// writePlaylist writes an M3U playlist of Groove Salad and Drone Zone.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the playlist's path.
func writePlaylist(t *testing.T) string {
	t.Helper()

	playlist := filepath.Join(t.TempDir(), "radio.m3u")
	require.NoError(t, os.WriteFile(playlist, []byte("#EXTM3U\n"+
		"#EXTINF:-1,Groove Salad\nhttps://ice.somafm.com/groovesalad-256-mp3\n"+
		"#EXTINF:-1,Drone Zone\nhttps://ice.somafm.com/dronezone-128-mp3\n"), 0o600))

	return playlist
}

// TestImportStations covers importing a playlist while no gofi runs, with a name already in use
// skipped.
func TestImportStations(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addStation(ctx, &out, data, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		&radioflags.AddFlags{}))

	out.Reset()
	require.NoError(t, importStations(ctx, &out, data, writePlaylist(t)))
	assert.Equal(t, "Added 1 stations, skipped 1 already added.\n", out.String())
	assert.Contains(t, listed(t, data), "Drone Zone")
}

// TestImportStationsRefusals covers a missing playlist and one without streams.
func TestImportStationsRefusals(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, importStations(ctx, &out, data, filepath.Join(t.TempDir(), "missing.m3u")), os.ErrNotExist)

	empty := filepath.Join(t.TempDir(), "empty.m3u")
	require.NoError(t, os.WriteFile(empty, []byte("#EXTM3U\n"), 0o600))
	require.ErrorIs(t, importStations(ctx, &out, data, empty), stations.ErrNoEntries)
}

// TestImportStationsWithInstance covers radio import while gofi runs: the command reads the
// playlist itself and sends its stations to the running gofi, which adds them.
func TestImportStationsWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	entries := []stations.Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().ImportStations(mock.Anything, entries).Return(stations.Tally{Added: 1, Skipped: 1}, nil).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, importStations(t.Context(), &out, data, writePlaylist(t)))
	assert.Equal(t, "Added 1 stations, skipped 1 already added.\n", out.String())
}
