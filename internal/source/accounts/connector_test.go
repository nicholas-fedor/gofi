// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// recorder collects registered sources by key.
type recorder map[string]source.Player

// errRefused is the failure the refusing opener returns.
var errRefused = errors.New("refused")

// Register records a source.
//
// Parameters:
//   - name: the source key.
//   - player: the source's player.
func (r recorder) Register(name string, player source.Player) {
	r[name] = player
}

// connectKind is a kind that only builds servers, with its function.
type connectKind func(
	acct *Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (source.Server, error)

// Begin refuses every sign-in.
//
// Returns:
//   - signin.Flow: nil.
//   - error: [signin.ErrUnknownMethod].
func (connectKind) Begin(
	context.Context, string, *signin.Inputs, *Account, secrets.Store, *http.Client,
) (signin.Flow, error) {
	return nil, signin.ErrUnknownMethod
}

// Check refuses every check.
//
// Returns:
//   - signin.Result: nothing.
//   - error: errRefused.
func (connectKind) Check(
	context.Context, *Account, map[string]secrets.Secret, secrets.Store, *http.Client,
) (signin.Result, error) {
	return signin.Result{}, errRefused
}

// Keeps reports that every sign-in keeps credentials.
//
// Returns:
//   - bool: true.
func (connectKind) Keeps(string) bool {
	return true
}

// Revise returns the account as it is.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - Account: the account.
//   - error: nil.
func (connectKind) Revise(acct *Account, _ *signin.Inputs) (Account, error) {
	return *acct, nil
}

// Connect builds the server with the kind's function, as [Serve] lists it.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source.
//   - source.Player: the server's player.
func (k connectKind) Connect(
	ctx context.Context, acct *Account, creds secrets.Store, client *http.Client,
) (source.Connection, source.Player) {
	return Serve(ctx, acct, creds, func(stored map[string]secrets.Secret) (source.Server, error) {
		return k(acct, stored, creds, client)
	})
}

// stubOpener returns a kind that hands out a server with its own playback source, and records
// the details it was called with.
//
// Parameters:
//   - t: the test.
//   - got: receives the account and the token field each call opens with.
//
// Returns:
//   - connectKind: the kind.
func stubOpener(t *testing.T, got *[]string) connectKind {
	t.Helper()

	return func(acct *Account, fields map[string]secrets.Secret, _ secrets.Store, _ *http.Client) (source.Server, error) {
		*got = append(*got, acct.Name+"="+fields["token"].Reveal())

		server := sourcemocks.NewMockServer(t)
		server.EXPECT().Source().Return(sourcemocks.NewMockSeekable(t)).Maybe()

		return server, nil
	}
}

// refusingOpener is an opener that refuses every account.
//
// Returns:
//   - source.Server: nil.
//   - error: [errRefused].
func refusingOpener(*Account, map[string]secrets.Secret, secrets.Store, *http.Client) (source.Server, error) {
	return nil, errRefused
}

// TestConnect covers building a server with its kind's opener from the stored credentials, and
// the failures: a kind with no opener, a credential missing from the store, which signing in
// again fixes, and the opener's own refusal. The connector keeps its own copy of the openers.
func TestConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	acct, err := Add(ctx, db, creds, &Account{Kind: KindJellyfin, Name: "den", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("tok")})
	require.NoError(t, err)

	var opened []string

	openers := map[string]Kind{KindJellyfin: stubOpener(t, &opened)}
	connector := NewConnector(openers)
	openers[KindJellyfin] = connectKind(refusingOpener)

	conn, player := connector.Connect(ctx, creds, &acct, http.DefaultClient)
	require.NoError(t, conn.Err)
	assert.NotNil(t, player.Open)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.Equal(t, []string{"den=tok"}, opened)

	conn, _ = Connector{kinds: nil}.Connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, ErrUnknownKind, "the zero connector knows no kind")

	refusing := NewConnector(map[string]Kind{KindJellyfin: connectKind(refusingOpener)})
	conn, player = refusing.Connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, errRefused)
	assert.Nil(t, player.Open)

	require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, "token")))

	conn, _ = connector.Connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, source.ErrSignIn)
	require.ErrorIs(t, conn.Err, secrets.ErrNotFound)
	assert.Equal(t, source.StatusSignIn, conn.Status)
	assert.Len(t, opened, 1, "nothing opens without the credentials")
}

// TestEnlist covers an account joining the registrar under its key when its server builds, and
// one whose server cannot be built coming back with the reason and registering nothing.
func TestEnlist(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	acct, err := Add(ctx, db, creds, &Account{Kind: KindSubsonic, Name: "home", URL: "https://music.example"},
		map[string]secrets.Secret{"token": secrets.New("key")})
	require.NoError(t, err)

	var opened []string

	registered := recorder{}
	conn := NewConnector(map[string]Kind{KindSubsonic: stubOpener(t, &opened)}).
		Enlist(ctx, creds, &acct, registered, http.DefaultClient)
	require.NoError(t, conn.Err)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.Contains(t, registered, acct.Key())

	missing := recorder{}
	conn = NewConnector(map[string]Kind{KindSubsonic: connectKind(refusingOpener)}).
		Enlist(ctx, creds, &acct, missing, http.DefaultClient)
	require.ErrorIs(t, conn.Err, errRefused)
	require.ErrorContains(t, conn.Err, "connect home")
	assert.Equal(t, acct.Key(), conn.Key)
	assert.Empty(t, missing)
}

// TestRegister covers every account coming back in name order with its source or the reason it
// has none, only the sources that build registering their players, and a database that cannot
// list the accounts.
func TestRegister(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	add := func(acct *Account) Account {
		added, err := Add(ctx, db, creds, acct, map[string]secrets.Secret{"token": secrets.New(acct.Name)})
		require.NoError(t, err)

		return added
	}

	home := add(&Account{Kind: KindSubsonic, Name: "home", URL: "https://music.example"})
	add(&Account{Kind: KindJellyfin, Name: "den", URL: "https://jf.example"})
	add(&Account{Kind: KindYouTube, Name: "youtube", URL: "https://www.youtube.com"})
	add(&Account{Kind: KindSoundCloud, Name: "soundcloud", URL: "https://soundcloud.com"})

	var opened []string

	connector := NewConnector(map[string]Kind{
		KindSubsonic: stubOpener(t, &opened), KindJellyfin: connectKind(refusingOpener),
		KindYouTube: connectKind(refusingOpener), KindSoundCloud: connectKind(refusingOpener),
	})
	registered := recorder{}

	conns, err := connector.Register(ctx, db, creds, registered, http.DefaultClient)
	require.NoError(t, err)
	require.Len(t, conns, 4)

	names := []string{conns[0].Name, conns[1].Name, conns[2].Name, conns[3].Name}
	assert.Equal(t, []string{"den", "home", "soundcloud", "youtube"}, names)
	require.ErrorIs(t, conns[0].Err, errRefused)
	require.NoError(t, conns[1].Err)
	assert.Equal(t, home.Key(), conns[1].Key)
	require.ErrorIs(t, conns[2].Err, errRefused)
	require.ErrorIs(t, conns[3].Err, errRefused)
	assert.Equal(t, []string{"home=home"}, opened)
	assert.Equal(t, []string{home.Key()}, slices.Collect(maps.Keys(registered)))

	require.NoError(t, db.Close())

	conns, err = connector.Register(ctx, db, creds, recorder{}, http.DefaultClient)
	require.Error(t, err)
	assert.Nil(t, conns)
}
