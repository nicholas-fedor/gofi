// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// The account the token server accepts.
const (
	// tokenUser is the user name.
	tokenUser = "nick"
	// tokenPassword is the password the token is made from.
	tokenPassword = "correct horse"
)

// tokenServer is a fake Navidrome that takes a salted token made from tokenPassword, answers
// pings, and counts its albums in the header Navidrome sends the total in, unless total is
// empty. It is closed when the test ends.
//
// Parameters:
//   - t: the test.
//   - total: the album count to send, or "" to send none.
//
// Returns:
//   - *httptest.Server: the server.
func tokenServer(t *testing.T, total string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		sum := md5.Sum([]byte(tokenPassword + query.Get("s")))

		w.Header().Set("Content-Type", "application/json")

		if query.Get("u") != tokenUser || query.Get("t") != hex.EncodeToString(sum[:]) {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		if strings.HasPrefix(r.URL.Path, "/rest/getAlbumList2") && total != "" {
			w.Header().Set("X-Total-Count", total)
		}

		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.58.0","openSubsonic":true}}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// tokenAuth returns the credentials of tokenUser made from password.
func tokenAuth(t *testing.T, password string) subsonic.Auth {
	t.Helper()

	auth, err := subsonic.TokenAuth(tokenUser, secrets.New(password))
	require.NoError(t, err)

	return auth
}

// openStore opens an empty database in the test's directory, closed when the test ends.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// TestLoginSubsonic covers a login that reads the server's software and its album count, one
// whose server counts nothing, and the ways it fails: a refused password and an address that
// is not http or https.
func TestLoginSubsonic(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	login, err := LoginSubsonic(ctx, tokenServer(t, "2104").URL, tokenAuth(t, tokenPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Server.Type)
	assert.Equal(t, "0.58.0", login.Server.Version)
	assert.Equal(t, 2104, login.Albums)

	login, err = LoginSubsonic(ctx, tokenServer(t, "").URL, tokenAuth(t, tokenPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, subsonic.TotalUnknown, login.Albums)

	_, err = LoginSubsonic(ctx, tokenServer(t, "").URL, tokenAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)

	_, err = LoginSubsonic(ctx, "music.example", tokenAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadURL)
}

// TestAddSubsonic covers adding a server, which keeps only the salted token and its salt in the
// secrets store and records the software the server names, and the adds that store nothing: a
// bad name, a refused password, and a name already taken.
func TestAddSubsonic(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := tokenServer(t, "12")

	added, login, err := AddSubsonic(ctx, db, creds, "Navidrome", server.URL, tokenAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, 12, login.Albums)
	assert.Equal(t, "navidrome", added.Server)
	assert.Equal(t, tokenUser, added.User)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)

	for item, value := range creds.Items() {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is not stored, %s", item)
	}

	_, _, err = AddSubsonic(ctx, db, creds, "local", server.URL, tokenAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, _, err = AddSubsonic(ctx, db, creds, "Other", server.URL, tokenAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)

	_, _, err = AddSubsonic(ctx, db, creds, "Navidrome", server.URL, tokenAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrExists)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "only the first add stored an account")
	assert.Len(t, creds.Items(), 2, "only the first add stored credentials")
}

// TestRelinkSubsonic covers signing in to a Subsonic source again, which keeps its ID and
// stores the new salted token, and a refused password, which changes nothing.
func TestRelinkSubsonic(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := tokenServer(t, "")

	added, _, err := AddSubsonic(ctx, db, creds, "Navidrome", server.URL, tokenAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)

	before := creds.Items()

	_, err = RelinkSubsonic(ctx, db, creds, &added, server.URL, tokenAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)
	assert.Equal(t, before, creds.Items(), "a refused login stores nothing")

	relinked, err := RelinkSubsonic(ctx, db, creds, &added, server.URL, tokenAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.NotEqual(t, before, creds.Items(), "a new salt and token are stored")
}

// TestDescribeSubsonic covers naming servers that report more or less about themselves.
func TestDescribeSubsonic(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "navidrome 0.53.3", DescribeSubsonic(&subsonic.Server{Type: "navidrome", Version: "0.53.3"}))
	assert.Equal(t, "gonic", DescribeSubsonic(&subsonic.Server{Type: "gonic"}))
	assert.Equal(t, "Subsonic API 1.16.1", DescribeSubsonic(&subsonic.Server{API: "1.16.1"}))
}

// TestEnlist covers one account joining the registrar under its key when its server builds,
// and one whose credentials are gone coming back with the reason and registering nothing.
func TestEnlist(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	_, creds, acct := fixture(t, server.URL)
	registered := recorder{}

	conn := Enlist(t.Context(), creds, &acct, registered, httpx.NewClient())
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Server)
	assert.Equal(t, acct.ID, conn.Acct.ID)
	assert.Contains(t, registered, acct.Key())

	require.NoError(t, creds.Delete(t.Context(), secrets.Item(acct.ID, "apikey")))

	missing := recorder{}
	conn = Enlist(t.Context(), creds, &acct, missing, httpx.NewClient())
	require.ErrorIs(t, conn.Err, sources.ErrSignIn)
	assert.Nil(t, conn.Server)
	assert.Empty(t, missing)
}
