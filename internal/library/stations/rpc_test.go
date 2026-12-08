// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// serveStations serves the station methods of the library of db on a socket until the test
// ends. It returns a client of it.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - *ipc.Client: the client.
func serveStations(t *testing.T, db *store.Store) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, NewLibrary(db))

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, srv.Serve(ctx, ln)) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	return client
}

// TestRPCStations covers radio.add, radio.import and radio.remove crossing the socket:
//   - the library receives the station and every detail the user gave or radio-browser lists.
//   - the name it was added under comes back.
//   - the playlist's stations are added, with a name taken left out.
//   - a station is removed.
//   - each refusal is the caller's mistake, with the library's own message.
func TestRPCStations(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)
	remote := Remote{Client: serveStations(t, db)}
	details := Details{
		Genre: "Ambient / downtempo", Country: "us", Codec: "MP3", Homepage: "https://somafm.com/groovesalad/",
		UUID: "960e57c5-0601-11e8-ae97-52543be04c81", Kbps: 128, Variable: true,
	}

	added, err := remote.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3", details)
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", added.Name, "the name the station was added under")

	groove, err := Find(ctx, db, "Groove Salad")
	require.NoError(t, err)
	assert.Equal(t, "US", groove.Country)
	assert.Equal(t, details.UUID, groove.UUID)
	assert.Equal(t, 128, groove.Kbps)

	_, err = remote.AddStation(ctx, "a", "ftp://radio.example/a", Details{})
	assert.Equal(t, &ipc.Error{Message: errBadURL.Error() + `: "ftp://radio.example/a"`, Code: ipc.CodeInvalidParams}, err)

	_, err = remote.AddStation(ctx, "b", "https://radio.example/b", Details{UUID: "x"})
	assert.Equal(t, &ipc.Error{Message: errBadDetails.Error() + `: station id "x"`, Code: ipc.CodeInvalidParams}, err)

	tally, err := remote.ImportStations(ctx, []Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	})
	require.NoError(t, err)
	assert.Equal(t, Tally{Added: 1, Skipped: 1}, tally)

	_, err = remote.ImportStations(ctx, []Entry{{Name: "Bad", URL: "ftp://radio.example/bad"}})
	assert.Equal(t, &ipc.Error{Message: errBadURL.Error() + `: "ftp://radio.example/bad"`, Code: ipc.CodeInvalidParams}, err)

	require.NoError(t, remote.RemoveStation(ctx, "Drone Zone"))

	err = remote.RemoveStation(ctx, "nope")
	assert.Equal(t, &ipc.Error{Message: ErrNoStation.Error() + ": nope", Code: ipc.CodeInvalidParams}, err)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1)
}

// TestRPCStationsFail covers a library whose store fails. The failure comes back under what the
// call was doing. It is the instance's own failure rather than the caller's mistake.
func TestRPCStationsFail(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	remote := Remote{Client: serveStations(t, db)}

	require.NoError(t, db.Close())

	err := remote.RemoveStation(t.Context(), "Drone Zone")

	rpcErr, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
	assert.Contains(t, rpcErr.Message, "remove station: ")
}
