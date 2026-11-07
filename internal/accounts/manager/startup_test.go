// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/mocks"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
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

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example"},
		{Kind: accounts.KindPlex, Name: "attic", URL: "https://plex.example"},
	} {
		_, err := accounts.Add(ctx, f.db, f.creds, &acct, map[string]secrets.Secret{"token": secrets.New("tok")})
		require.NoError(t, err)
	}

	var opened []string

	registry := source.NewRegistry()
	connector := NewConnector(map[string]accounts.Kind{accounts.KindJellyfin: stubOpener(t, &opened)})

	creds := connector.Start(ctx, f.db, f.open, registry, http.DefaultClient, &f.log)
	conns := registry.All()
	require.Len(t, conns, 2)
	assert.Same(t, f.creds, creds)
	assert.Equal(t, 1, f.opens)
	require.ErrorIs(t, conns[0].Err, ErrUnknownKind, "attic comes first by name")
	require.NoError(t, conns[1].Err)
	assert.Len(t, playing(registry), 1)
	assert.Contains(t, f.logged.String(), "some sources are off")
}

// TestStartWithoutCredentials covers an instance whose only source keeps no credentials, such as
// a YouTube source without a Google account: it registers, and the secrets store is never
// opened.
func TestStartWithoutCredentials(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)

	_, err := accounts.Add(t.Context(), f.db, nil, &accounts.Account{Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com"}, nil)
	require.NoError(t, err)

	var opened []string

	registry := source.NewRegistry()
	connector := NewConnector(map[string]accounts.Kind{accounts.KindYouTube: stubOpener(t, &opened)})

	creds := connector.Start(t.Context(), f.db, f.open, registry, nil, &f.log)
	conns := registry.All()
	require.Len(t, conns, 1)
	require.NoError(t, conns[0].Err)
	assert.Len(t, playing(registry), 1)
	assert.Nil(t, creds)
	assert.Zero(t, f.opens)
}

// TestStartLocked covers a secrets store that cannot be opened, which is logged. Every source
// that keeps credentials fails with the reason. A source that keeps none still registers.
func TestStartLocked(t *testing.T) {
	t.Parallel()

	f := newStartFixture(t)
	ctx := t.Context()

	_, err := accounts.Add(ctx, f.db, f.creds, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "YouTube", URL: "https://www.youtube.com", Extra: map[string]string{"mode": "google"},
	}, map[string]secrets.Secret{"client_id": secrets.New("id")})
	require.NoError(t, err)

	_, err = accounts.Add(ctx, f.db, f.creds, &accounts.Account{Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("tok")})
	require.NoError(t, err)

	_, err = accounts.Add(ctx, f.db, nil, &accounts.Account{Kind: accounts.KindYouTube, Name: "tube", URL: "https://www.youtube.com"}, nil)
	require.NoError(t, err)

	locked := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrNoFile }

	var opened []string

	registry := source.NewRegistry()
	stub := stubOpener(t, &opened)
	connector := NewConnector(map[string]accounts.Kind{accounts.KindJellyfin: stub, accounts.KindYouTube: stub})

	creds := connector.Start(ctx, f.db, locked, registry, nil, &f.log)
	conns := registry.All()
	require.Len(t, conns, 3)
	assert.Equal(t, []string{"den", "tube", "YouTube"}, []string{conns[0].Name, conns[1].Name, conns[2].Name})
	require.ErrorIs(t, conns[0].Err, secrets.ErrNoFile)
	require.NoError(t, conns[1].Err, "a source that keeps no credentials plays")
	require.ErrorIs(t, conns[2].Err, secrets.ErrNoFile)
	assert.Equal(t, []string{"tube="}, opened)
	assert.Len(t, playing(registry), 1)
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

	registry := source.NewRegistry()

	creds := NewConnector(nil).Start(t.Context(), f.db, f.open, registry, nil, &f.log)
	assert.Empty(t, registry.All())
	assert.Nil(t, creds)
	assert.Contains(t, f.logged.String(), "music servers are off")
}

// TestReadOnlySecrets covers the credentials a check reads. A check and a read reach the
// store. A renewed credential is dropped without reaching it, and a delete is refused without
// reaching it. The mock expects only the check and the read, so a write that got through fails
// the test.
func TestReadOnlySecrets(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := mocks.NewMockStore(t)
	store.EXPECT().Check(mock.Anything).Return(secrets.ErrUnavailable).Once()
	store.EXPECT().Get(mock.Anything, "source.1.token").Return(secrets.New("stored"), nil).Once()

	lent := readOnlySecrets{store: store}

	require.ErrorIs(t, lent.Check(ctx), secrets.ErrUnavailable)

	value, err := lent.Get(ctx, "source.1.token")
	require.NoError(t, err)
	assert.Equal(t, "stored", value.Reveal())

	require.NoError(t, lent.Set(ctx, map[string]secrets.Secret{"source.1.token": secrets.New("renewed")}), "a renewal still works")
	require.ErrorIs(t, lent.Delete(ctx, "source.1.token"), errChangesNoCredential)
}
