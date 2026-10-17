// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiocli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// openSession opens the session of a data directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - *session.Session: the session.
func openSession(t *testing.T, data string) *session.Session {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// listed lists the stations of a data directory, with its session open only for the list.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - string: the list.
func listed(t *testing.T, data string) string {
	t.Helper()

	sess, err := session.Open(t.Context(), data)
	require.NoError(t, err)

	defer func() { assert.NoError(t, sess.Close()) }()

	var out bytes.Buffer

	require.NoError(t, List(t.Context(), &out, sess))

	return out.String()
}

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

// noDetails is what a user who gives no details says about a station.
var noDetails = stations.Details{Genre: "", Country: ""}

// TestRadioCommands covers adding with and without details, importing with a duplicate
// skipped, listing with the details given or reported, and removing stations, each command
// opening the data directory's session itself while no gofi runs.
func TestRadioCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	assert.Contains(t, listed(t, data), "No stations yet")

	var out bytes.Buffer

	require.NoError(t, Add(ctx, &out, data, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3",
		stations.Details{Genre: "Ambient / downtempo", Country: "us"}))
	assert.Equal(t, "Added Groove Salad.\n", out.String())

	require.NoError(t, Add(ctx, &out, data, "Paradise", "https://radio.example/flac", noDetails))

	out.Reset()
	require.NoError(t, Import(ctx, &out, data, writePlaylist(t)))
	assert.Equal(t, "Added 1 stations, skipped 1 already added.\n", out.String())

	sess := openSession(t, data)
	require.NoError(t, stations.Fill(ctx, sess.Store, "https://ice.somafm.com/groovesalad-128-mp3", playback.Stream{
		Name: "", Genre: "Chill", Description: "", Variable: false, ICY: true,
		Format: playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	}))
	require.NoError(t, stations.Fill(ctx, sess.Store, "https://radio.example/flac", playback.Stream{
		Name: "", Genre: "", Description: "", Variable: true, ICY: false,
		Format: playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 900},
	}))
	require.NoError(t, sess.Close())

	row := "%-14s%-21s%-6s%-11s%-4s%s\n"
	assert.Equal(t, fmt.Sprintf(row, "Drone Zone", "", "", "", "", "https://ice.somafm.com/dronezone-128-mp3")+
		fmt.Sprintf(row, "Groove Salad", "Ambient / downtempo", "MP3", "128 kbps", "US",
			"https://ice.somafm.com/groovesalad-128-mp3")+
		fmt.Sprintf(row, "Paradise", "", "FLAC", "~900 kbps", "", "https://radio.example/flac"), listed(t, data))

	out.Reset()
	require.NoError(t, Remove(ctx, &out, data, "Drone Zone"))
	assert.Equal(t, "Removed Drone Zone.\n", out.String())
}

// TestRadioRefusals covers a duplicate, a bad country, a missing station, a missing playlist and
// one without streams, and an import whose database is closed failing.
func TestRadioRefusals(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, Add(ctx, &out, data, "a", "http://radio.example/a", noDetails))
	require.ErrorIs(t, Add(ctx, &out, data, "a", "http://radio.example/a", noDetails), stations.ErrExists)
	require.ErrorIs(t, Add(ctx, &out, data, "b", "http://radio.example/b",
		stations.Details{Genre: "", Country: "USA"}), stations.ErrBadCountry)
	require.ErrorIs(t, Remove(ctx, &out, data, "nope"), stations.ErrNoStation)
	require.ErrorIs(t, Import(ctx, &out, data, filepath.Join(t.TempDir(), "missing.m3u")), os.ErrNotExist)

	empty := filepath.Join(t.TempDir(), "empty.m3u")
	require.NoError(t, os.WriteFile(empty, []byte("#EXTM3U\n"), 0o600))
	require.ErrorIs(t, Import(ctx, &out, data, empty), stations.ErrNoEntries)

	sess := openSession(t, data)
	require.NoError(t, sess.Close())

	_, err := sessionStations{sess: sess}.ImportStations(ctx, []stations.Entry{{Name: "x", URL: "http://radio.example/x"}})
	require.Error(t, err)
}

// TestRadioWithInstance covers radio add, import and remove while gofi runs: the running gofi
// makes each change, the command reads the playlist itself and sends its stations, and the
// output matches the output without an instance. A refusal of the running gofi reads as its own
// message.
func TestRadioWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctx := t.Context()
	details := stations.Details{Genre: "Ambient / downtempo", Country: "us"}
	entries := []stations.Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().AddStation(mock.Anything, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details).
		Return(stations.Station{Name: "Groove Salad"}, nil).Once()
	keeper.EXPECT().AddStation(mock.Anything, "a", "http://radio.example/a", noDetails).
		Return(stations.Station{}, stations.ErrExists).Once()
	keeper.EXPECT().ImportStations(mock.Anything, entries).Return(stations.Tally{Added: 1, Skipped: 1}, nil).Once()
	keeper.EXPECT().RemoveStation(mock.Anything, "Drone Zone").Return(nil).Once()

	ipctest.Serve(t, data, keeper)

	var out bytes.Buffer

	require.NoError(t, Add(ctx, &out, data, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details))
	require.NoError(t, Import(ctx, &out, data, writePlaylist(t)))
	require.NoError(t, Remove(ctx, &out, data, "Drone Zone"))
	assert.Equal(t, "Added Groove Salad.\nAdded 1 stations, skipped 1 already added.\nRemoved Drone Zone.\n",
		out.String())

	err := Add(ctx, &out, data, "a", "http://radio.example/a", noDetails)
	require.Error(t, err)
	assert.Equal(t, stations.ErrExists.Error(), err.Error())
}
