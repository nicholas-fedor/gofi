// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestForgetGoogle covers forgetting a source's Google account. It needs the secrets store to
// delete the client and the refresh token. Then it records the cookies it is given with no
// channel and no credentials. Forgetting a source that keeps nothing never opens the store, and a
// source the database does not hold is refused.
func TestForgetGoogle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openDB(t)
	creds := secretstest.NewMemory()

	acct, err := accounts.Add(ctx, db, creds, &accounts.Account{
		Added: time.Time{}, Kind: accounts.KindYouTube, Name: "yt", URL: "https://www.youtube.com", User: "nick",
		Server: "", Extra: map[string]string{extraMode: modeGoogle}, Fields: nil, ID: 0, InSearch: true,
	}, map[string]secrets.Secret{
		signin.FieldClientID: secrets.New("id"), signin.FieldClientSecret: secrets.New("secret"), signin.FieldRefreshToken: secrets.New("token"),
	})
	require.NoError(t, err)
	require.True(t, KeepsGoogle(&acct))

	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	_, err = ForgetGoogle(ctx, db, nil, &acct, firefox)
	require.ErrorIs(t, err, secrets.ErrUnavailable, "the Google secrets cannot be left behind")

	back, err := ForgetGoogle(ctx, db, creds, &acct, firefox)
	require.NoError(t, err)
	assert.Equal(t, acct.ID, back.ID)
	assert.Empty(t, back.User, "the channel goes with the Google account")
	assert.Empty(t, back.Fields)
	assert.False(t, KeepsGoogle(&back))
	assert.Empty(t, creds.Items(), "the client and the refresh token are deleted")

	login, err := LoginOf(&back)
	require.NoError(t, err)
	assert.Equal(t, "cookies from Firefox", login.Summary())

	none, err := ForgetGoogle(ctx, db, nil, &back, nil)
	require.NoError(t, err, "forgetting with nothing kept never opens the store")
	assert.Empty(t, none.Extra)

	gone := none
	gone.ID += 100

	_, err = ForgetGoogle(ctx, db, nil, &gone, nil)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// openDB opens a database of the test's own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database, closed when the test ends.
func openDB(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}
