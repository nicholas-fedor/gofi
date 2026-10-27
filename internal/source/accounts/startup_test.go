// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// startFixture holds a database for the startup registration and what it opens and logs.
type startFixture struct {
	// creds is the secrets store the opener hands out.
	creds *secretstest.Memory
	// db is the database.
	db *store.Store
	// logged holds what the registration logged.
	logged *bytes.Buffer
	// log writes to logged.
	log zerolog.Logger
	// opens counts the opens of the secrets store.
	opens int
}

// newStartFixture returns a fresh database, a secrets store and a logger that keeps its lines.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *startFixture: the fixture.
func newStartFixture(t *testing.T) *startFixture {
	t.Helper()

	logged := &bytes.Buffer{}

	return &startFixture{
		creds: secretstest.NewMemory(), db: openStore(t), logged: logged, log: zerolog.New(logged), opens: 0,
	}
}

// open opens the fixture's secrets store, counting the opens.
//
// Returns:
//   - secrets.Store: the store.
//   - error: nil.
//

func (f *startFixture) open(context.Context) (secrets.Store, error) {
	f.opens++

	return f.creds, nil
}

// TestStartServers covers registering a server's playback source with the store opened once,
// and the server that cannot be built, which comes back with its reason and is logged.
func TestStartServers(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)
	ctx := t.Context()

	for _, acct := range []Account{
		{Kind: KindJellyfin, Name: "den", URL: "https://jf.example"},
		{Kind: KindPlex, Name: "attic", URL: "https://plex.example"},
	} {
		_, err := Add(ctx, f.db, f.creds, &acct, map[string]secrets.Secret{"token": secrets.New("tok")})
		require.NoError(t, err)
	}

	var opened []string

	registered := recorder{}
	connector := NewConnector(map[string]Kind{KindJellyfin: stubOpener(t, &opened)})

	conns, creds := connector.Start(ctx, f.db, f.open, registered, http.DefaultClient, &f.log)
	require.Len(t, conns, 2)
	assert.Same(t, f.creds, creds)
	assert.Equal(t, 1, f.opens)
	require.ErrorIs(t, conns[0].Err, ErrUnknownKind, "attic comes first by name")
	require.NoError(t, conns[1].Err)
	assert.Len(t, registered, 1)
	assert.Contains(t, f.logged.String(), "some music servers are off")
}

// TestStartSkipsYouTube covers an instance whose only source is a YouTube source without a
// Google account: no server registers and the secrets store is never opened.
func TestStartSkipsYouTube(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)

	_, err := Add(t.Context(), f.db, nil, &Account{Kind: KindYouTube, Name: "youtube", URL: "https://www.youtube.com"}, nil)
	require.NoError(t, err)

	conns, creds := NewConnector(nil).Start(t.Context(), f.db, f.open, recorder{}, nil, &f.log)
	assert.Nil(t, conns)
	assert.Nil(t, creds)
	assert.Zero(t, f.opens)
}

// TestStartOpensForGoogle covers a YouTube source of a Google account, which opens the secrets
// store, and a store that cannot be opened, which is logged and leaves every server with the
// reason.
func TestStartOpensForGoogle(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)
	ctx := t.Context()

	_, err := Add(ctx, f.db, f.creds, &Account{
		Kind: KindYouTube, Name: "YouTube", URL: "https://www.youtube.com", Extra: map[string]string{"mode": "google"},
	}, map[string]secrets.Secret{"client_id": secrets.New("id")})
	require.NoError(t, err)

	_, err = Add(ctx, f.db, f.creds, &Account{Kind: KindJellyfin, Name: "den", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("tok")})
	require.NoError(t, err)

	locked := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrNoFile }

	var opened []string

	connector := NewConnector(map[string]Kind{KindJellyfin: stubOpener(t, &opened)})

	conns, creds := connector.Start(ctx, f.db, locked, recorder{}, nil, &f.log)
	require.Len(t, conns, 1, "the YouTube source is no server")
	assert.Empty(t, opened, "no server is built without the store")
	require.ErrorIs(t, conns[0].Err, secrets.ErrNoFile)
	assert.Nil(t, creds)
	assert.Contains(t, f.logged.String(), "sources with credentials are off")
	assert.Contains(t, f.logged.String(), secrets.ErrNoFile.Error())
}

// TestStartListFails covers a database whose accounts cannot be listed, which leaves the servers
// off and logs why.
func TestStartListFails(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)
	require.NoError(t, f.db.Close())

	conns, creds := NewConnector(nil).Start(t.Context(), f.db, f.open, recorder{}, nil, &f.log)
	assert.Nil(t, conns)
	assert.Nil(t, creds)
	assert.Contains(t, f.logged.String(), "music servers are off")
}

// TestUnreachable covers every account staying listed, in order and without a server, with the
// reason no server could be built, so the TUI still shows each one with its error.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	all := []Account{
		{ID: 3, Name: "parlor", Kind: KindSubsonic, Fields: []string{"token"}},
		{ID: 4, Name: "plex", Kind: KindPlex, Fields: []string{"token"}},
	}
	var opened []string

	connector := NewConnector(map[string]Kind{KindSubsonic: stubOpener(t, &opened), KindPlex: stubOpener(t, &opened)})

	conns := connector.unreachable(t.Context(), all, secrets.ErrUnavailable, nil)
	require.Len(t, conns, 2)

	for i, conn := range conns {
		assert.Equal(t, all[i].Key(), conn.Key)
		require.ErrorIs(t, conn.Err, secrets.ErrUnavailable)
	}

	assert.Empty(t, opened, "no server is built without the credentials")
	assert.Empty(t, connector.unreachable(t.Context(), nil, secrets.ErrUnavailable, nil))
}
