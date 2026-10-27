// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// passwordInputs returns the inputs of a password sign-in to the server at rawURL as tokenUser.
//
// Parameters:
//   - rawURL: the server's address.
//   - password: the password.
//
// Returns:
//   - *signin.Inputs: the inputs.
func passwordInputs(rawURL, password string) *signin.Inputs {
	return &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: rawURL, signin.FieldUser: tokenUser},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New(password)},
	}
}

// signIn signs in to the server at rawURL as tokenUser with password, through the kind's flow.
//
// Parameters:
//   - t: the test.
//   - rawURL: the server's address.
//   - password: the password.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the sign-in's failure.
func signIn(t *testing.T, rawURL, password string) (signin.Result, error) {
	t.Helper()

	flow, err := Kind{}.Begin(t.Context(), MethodPassword, passwordInputs(rawURL, password), httpx.NewClient())
	require.NoError(t, err)

	return signin.Finish(t.Context(), flow)
}

// addServer adds the server at rawURL as tokenUser under name, as gofi source add does.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the account's name.
//   - rawURL: the server's address.
//
// Returns:
//   - accounts.Account: the account as stored.
func addServer(t *testing.T, db *store.Store, creds secrets.Store, name, rawURL string) accounts.Account {
	t.Helper()

	found, err := signIn(t, rawURL, tokenPassword)
	require.NoError(t, err)

	added, err := accounts.Record(t.Context(), db, creds, accounts.KindSubsonic, name, &found)
	require.NoError(t, err)

	return added
}

// TestKindBegin covers a password sign-in, whose result keeps the salted token and never the
// password, names the account after the software and sums the server up, a refused password,
// and a method the kind does not offer.
func TestKindBegin(t *testing.T) {
	t.Parallel()

	server := tokenServer(t, "12")

	found, err := signIn(t, server.URL, tokenPassword)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", found.Name)
	assert.Equal(t, "navidrome", found.Software)
	assert.Equal(t, "Navidrome 0.58.0", found.Summary)
	assert.Equal(t, 12, found.Albums)
	assert.Equal(t, tokenUser, found.User)
	assert.Equal(t, server.URL, found.URL)
	assert.ElementsMatch(t, []string{"salt", "token"}, keysOf(found.Secrets))

	for field, value := range found.Secrets {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is no credential, %s", field)
	}

	_, err = signIn(t, server.URL, "wrong")
	require.ErrorIs(t, err, ErrBadCredentials)

	_, err = Kind{}.Begin(t.Context(), "pin", passwordInputs(server.URL, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, signin.ErrUnknownMethod)
}

// TestKindAPIKey covers an API key sign-in, which keeps the key alone.
func TestKindAPIKey(t *testing.T) {
	t.Parallel()

	in := &signin.Inputs{
		Text: map[string]string{signin.FieldURL: "https://music.example"}, Secrets: map[string]secrets.Secret{
			FieldAPIKey: secrets.New("key-1"),
		},
	}

	flow, err := Kind{}.Begin(t.Context(), MethodAPIKey, in, httpx.NewClient())
	require.NoError(t, err)
	require.NoError(t, flow.Close())

	auth := APIKeyAuth(secrets.New("key-1"))
	found := result("https://music.example", &auth, &Login{Software: Software{Type: "", API: "1.16.1"}, Albums: 3})
	assert.Equal(t, []string{"apikey"}, keysOf(found.Secrets))
	assert.Equal(t, "Subsonic API 1.16.1", found.Summary, "a server that names no software names its API")
	assert.Equal(t, Name, found.Name)
}

// TestKindRecord covers storing what a sign-in found, which keeps the software and the salted
// token, and the stores that keep nothing: a reserved name and a name already taken.
func TestKindRecord(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := tokenServer(t, "12")

	added := addServer(t, db, creds, "Navidrome", server.URL)
	assert.Equal(t, "navidrome", added.Server)
	assert.Equal(t, tokenUser, added.User)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)

	found, err := signIn(t, server.URL, tokenPassword)
	require.NoError(t, err)

	_, err = accounts.Record(ctx, db, creds, accounts.KindSubsonic, "local", &found)
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = accounts.Record(ctx, db, creds, accounts.KindSubsonic, "Navidrome", &found)
	require.ErrorIs(t, err, accounts.ErrExists)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "only the first add stored an account")
	assert.Len(t, creds.Items(), 2, "only the first add stored credentials")
}

// TestKindThroughManager covers the accounts manager signing in to Subsonic servers: adding the
// same software twice, which opens the secrets store once and names the second after the first,
// a test, which stores nothing, signing in again, which keeps the ID and stores a new token, and
// a refused password, which stores nothing.
func TestKindThroughManager(t *testing.T) {
	t.Parallel()

	server, creds, ctx := tokenServer(t, "2104"), secretstest.NewMemory(), t.Context()
	opens := 0
	m := openManager(t, func(context.Context) (secrets.Store, error) {
		opens++

		return creds, nil
	})
	accts, db, enlisted := m.accts, m.db, m.enlisted

	tested, err := accts.Test(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, managedTotal, tested.Albums)
	assert.Empty(t, creds.Items(), "a test stores nothing")

	first, found, err := accts.Add(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, "Navidrome", first.Acct.Name)
	assert.Equal(t, managedTotal, found.Albums)

	second, _, err := accts.Add(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Acct.Name)
	assert.Equal(t, 1, opens)
	assert.Len(t, enlisted, 2)

	before := creds.Items()

	relinked, err := accts.SignInAgain(ctx, first.Acct.Key(), MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, relinked.Acct.ID)
	assert.NotEqual(t, before, creds.Items(), "a new salt and token are stored")

	_, err = accts.SignInAgain(ctx, first.Acct.Key(), MethodPassword, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, ErrBadCredentials)

	_, _, err = accts.Add(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, "wrong"))
	require.ErrorIs(t, err, ErrBadCredentials)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 2, "a refused add stores nothing")
}

// keysOf returns the field names of credentials.
//
// Parameters:
//   - fields: the credentials.
//
// Returns:
//   - []string: the names, in no order.
func keysOf(fields map[string]secrets.Secret) []string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}

	return keys
}
