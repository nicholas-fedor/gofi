// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/accounts/mirror"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
)

// errRefused is the failure the refusing opener returns.
var errRefused = errors.New("refused")

// connectKind is a kind that only builds servers, with its function.
type connectKind func(
	acct *accounts.Account, fields map[string]secrets.Secret, creds secrets.Store, client *http.Client,
) (source.Server, error)

// Begin refuses every sign-in.
//
// Returns:
//   - signin.Flow: nil.
//   - error: [signin.ErrUnknownMethod].
func (connectKind) Begin(
	context.Context, string, *signin.Inputs, *accounts.Account, secrets.Store, *http.Client,
) (signin.Flow, error) {
	return nil, signin.ErrUnknownMethod
}

// Check refuses every check.
//
// Returns:
//   - signin.Result: nothing.
//   - error: the refusal.
func (connectKind) Check(
	context.Context, *accounts.Account, map[string]secrets.Secret, secrets.Store, *http.Client,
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

// Methods returns no sign-in method, since the tests begin with any.
//
// Returns:
//   - []signin.Method: none.
func (connectKind) Methods() []signin.Method {
	return nil
}

// Revise returns the account as it is.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - accounts.Account: the account.
//   - error: nil.
func (connectKind) Revise(acct *accounts.Account, _ *signin.Inputs) (accounts.Account, error) {
	return *acct, nil
}

// Connect builds the server with the kind's function.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - acct: the account.
//   - creds: the secrets store.
//   - client: the HTTP client.
//
// Returns:
//   - source.Connection: the source.
func (k connectKind) Connect(
	ctx context.Context, acct *accounts.Account, creds secrets.Store, client *http.Client,
) source.Connection {
	build := func(stored map[string]secrets.Secret) (source.Server, error) {
		return k(acct, stored, creds, client)
	}

	return accounts.Serve(ctx, acct, k.Declaration().Label, nil, creds, build)
}

// stubOpener returns a kind that hands out a server with its own playback source, and records the
// details it was called with.
//
// Parameters:
//   - t: the test.
//   - got: receives the account and the token field each call opens with.
//
// Returns:
//   - connectKind: the kind.
func stubOpener(t *testing.T, got *[]string) connectKind {
	t.Helper()

	return func(acct *accounts.Account, fields map[string]secrets.Secret, _ secrets.Store, _ *http.Client) (source.Server, error) {
		*got = append(*got, acct.Name+"="+fields["token"].Reveal())

		server := sourcemocks.NewMockServer(t)
		server.EXPECT().Source().Return(sourcemocks.NewMockSeekable(t)).Maybe()
		server.EXPECT().Shelves().Return(source.Shelves{Genres: nil, Decades: nil}).Maybe()
		server.EXPECT().Orders().Return(source.Orders{}).Maybe()
		server.EXPECT().Stars().Return(nil).Maybe()

		return server, nil
	}
}

// refusingOpener is an opener that refuses every account.
//
// Returns:
//   - source.Server: nil.
//   - error: the refusal.
func refusingOpener(*accounts.Account, map[string]secrets.Secret, secrets.Store, *http.Client) (source.Server, error) {
	return nil, errRefused
}

// TestConnect covers building a server with its kind's opener from the stored credentials, and
// these failures:
//   - a kind with no opener.
//   - a credential missing from the store, which signing in again fixes.
//   - the opener's own refusal.
//
// The connector copies the openers it is given.
func TestConnect(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	acct := accountstest.Add(t, db, creds, &accounts.Account{Kind: accounts.KindJellyfin, Name: "den", URL: "https://jf.example"},
		map[string]secrets.Secret{"token": secrets.New("tok")})

	var opened []string

	openers := map[string]accounts.Kind{accounts.KindJellyfin: stubOpener(t, &opened)}
	connector := NewConnector(openers)
	openers[accounts.KindJellyfin] = connectKind(refusingOpener)

	conn := connector.connect(ctx, creds, &acct, http.DefaultClient)
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Open)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.Equal(t, []string{"den=tok"}, opened)

	conn = Connector{kinds: nil}.connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, ErrUnknownKind, "the zero connector knows no kind")

	refusing := NewConnector(map[string]accounts.Kind{accounts.KindJellyfin: connectKind(refusingOpener)})
	conn = refusing.connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, errRefused)
	assert.Nil(t, conn.Open)

	require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, "token")))

	conn = connector.connect(ctx, creds, &acct, http.DefaultClient)
	require.ErrorIs(t, conn.Err, source.ErrSignIn)
	require.ErrorIs(t, conn.Err, secrets.ErrNotFound)
	assert.Equal(t, source.StatusSignIn, conn.Status)
	assert.Len(t, opened, 1, "nothing opens without the credentials")
}

// TestEnlist covers an account joining the registry under its key when its server builds, and
// one whose server cannot be built coming back with the reason and registering nothing.
func TestEnlist(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	acct := accountstest.Add(t, db, creds, &accounts.Account{Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example"},
		map[string]secrets.Secret{"token": secrets.New("key")})

	var opened []string

	registry := source.NewRegistry()
	conn := NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: stubOpener(t, &opened)}).
		enlist(ctx, creds, &acct, registry, http.DefaultClient)
	require.NoError(t, conn.Err)
	assert.Equal(t, acct.Key(), conn.Key)
	assert.True(t, plays(registry, acct.Key()))

	conn = NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: connectKind(refusingOpener)}).
		enlist(ctx, creds, &acct, registry, http.DefaultClient)
	require.ErrorIs(t, conn.Err, errRefused)
	require.ErrorContains(t, conn.Err, "connect home")
	assert.Equal(t, acct.Key(), conn.Key)
	assert.False(t, plays(registry, acct.Key()), "a source that could not be built plays nothing")
	assert.Len(t, registry.All(), 1, "it still lists")
}

// TestConnectMirrored covers a connector that was given the keeper of the mirror's copies. A music
// server it builds lists from the copies and loads its pages as a scrollbar moves. Without the
// keeper, the server lists everything itself.
func TestConnectMirrored(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	acct := accountstest.Add(t, db, creds, &accounts.Account{Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example"},
		map[string]secrets.Secret{"token": secrets.New("key")})

	var opened []string

	log := zerolog.Nop()
	connector := NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: stubOpener(t, &opened)})

	plain := connector.connect(ctx, creds, &acct, http.DefaultClient)
	require.NoError(t, plain.Err)
	assert.False(t, plain.Paging.Local)

	copied := connector.Mirrored(mirror.NewKeeper(mirror.New(db), &log)).connect(ctx, creds, &acct, http.DefaultClient)
	require.NoError(t, copied.Err)
	assert.True(t, copied.Paging.Local)
	assert.NotNil(t, copied.Mirror)
	assert.False(t, connector.connect(ctx, creds, &acct, http.DefaultClient).Paging.Local, "the connector itself stays as it was")
}

// plays reports whether registry plays the items of the source with key.
//
// Parameters:
//   - registry: the registry.
//   - key: the source's key.
//
// Returns:
//   - bool: whether the source has a player.
func plays(registry *source.Registry, key string) bool {
	_, err := registry.Lookup(key)

	return err == nil
}

// playing returns the keys of the listed sources registry plays.
//
// Parameters:
//   - registry: the registry.
//
// Returns:
//   - []string: the keys, in the registry's order.
func playing(registry *source.Registry) []string {
	var keys []string

	for _, conn := range registry.All() {
		if plays(registry, conn.Key) {
			keys = append(keys, conn.Key)
		}
	}

	return keys
}

// TestConnectorKind covers the kind a connector hands out by its account kind, and a kind it was
// not given.
func TestConnectorKind(t *testing.T) {
	t.Parallel()

	given := &fakeKind{}
	connector := NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: given})

	kind, err := connector.accountKind(accounts.KindSubsonic)
	require.NoError(t, err)
	assert.Same(t, given, kind)

	_, err = connector.accountKind(accounts.KindPlex)
	require.ErrorIs(t, err, ErrUnknownKind)
}

// TestConnectorDeclaration covers what a connector hands out of a kind it was given and the refusal
// of a kind it was not given.
func TestConnectorDeclaration(t *testing.T) {
	t.Parallel()

	given := &fakeKind{}
	connector := NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: given})

	decl, err := connector.Declaration(accounts.KindSubsonic)
	require.NoError(t, err)
	assert.Equal(t, given.Declaration(), decl)

	_, err = connector.Declaration(accounts.KindPlex)
	require.ErrorIs(t, err, ErrUnknownKind)
}

// Declaration declares nothing beyond the kind's name.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (connectKind) Declaration() accounts.Declaration {
	return accounts.Declaration{Name: "connect"}
}

// MethodOf tells no methods apart.
//
// Returns:
//   - string: "".
func (connectKind) MethodOf(*accounts.Account) string {
	return ""
}

// Summary describes the account as a server's.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the summary.
//   - error: nil.
func (connectKind) Summary(acct *accounts.Account) (string, error) {
	return acct.Summary(), nil
}

// CheckEdit takes every edit.
//
// Returns:
//   - error: nil.
func (connectKind) CheckEdit(*accounts.Account, *signin.Inputs) error {
	return nil
}

// PlanEdit plans an edit that revises the account with no sign-in.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (connectKind) PlanEdit(*accounts.Account, *signin.Inputs) (accounts.EditPlan, error) {
	return accounts.EditPlan{}, nil
}

// SameLibrary reports whether the account's user is the same.
//
// Parameters:
//   - before: the account before.
//   - after: the account after.
//
// Returns:
//   - bool: whether the users are equal.
func (connectKind) SameLibrary(before, after *accounts.Account) bool {
	return before.User == after.User
}
