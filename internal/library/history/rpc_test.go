// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// serveLog serves the history method of the log of db on a socket until the test ends, and
// returns a client of it.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//
// Returns:
//   - *ipc.Client: the client.
func serveLog(t *testing.T, db *store.Store) *ipc.Client {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, NewLog(db))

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

// TestRPCClear covers clearing the running gofi's history over the socket:
//   - the count of plays comes back.
//   - the plays are gone.
//   - a store that fails says so.
//   - a closed connection fails.
func TestRPCClear(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := newStore(t)
	client := serveLog(t, db)
	remote := Remote{Client: client}

	for i := range 2 {
		require.NoError(t, NewLog(db).Record(ctx, &Heard{
			Started: time.Now(), StreamTitle: "", Item: entry(uint64(i), "Angel", 0).Item, Heard: 30 * time.Second,
		}))
	}

	cleared, err := remote.Clear(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, cleared)

	cleared, err = remote.Clear(ctx)
	require.NoError(t, err)
	assert.Zero(t, cleared)

	require.NoError(t, db.Close())

	_, err = remote.Clear(ctx)

	wire, ok := errors.AsType[*ipc.Error](err)
	require.True(t, ok, "%v", err)
	assert.NotEqual(t, ipc.CodeInvalidParams, wire.Code, "the failure is no refusal")
	assert.Contains(t, wire.Message, "clear history: ")

	require.NoError(t, client.Close())

	_, err = remote.Clear(ctx)
	require.Error(t, err)
}
