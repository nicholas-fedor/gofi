// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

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

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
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

// passwordAuth returns the credentials of tokenUser made from password.
func passwordAuth(t *testing.T, password string) Auth {
	t.Helper()

	auth, err := TokenAuth(tokenUser, secrets.New(password))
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

// TestLogIn covers a login that reads the server's software and its album count, one
// whose server counts nothing, and the ways it fails: a refused password and an address that
// is not http or https.
func TestLogIn(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	login, err := LogIn(ctx, tokenServer(t, "2104").URL, passwordAuth(t, tokenPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Software.Type)
	assert.Equal(t, "0.58.0", login.Software.Version)
	assert.Equal(t, 2104, login.Albums)

	login, err = LogIn(ctx, tokenServer(t, "").URL, passwordAuth(t, tokenPassword), httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, TotalUnknown, login.Albums)

	_, err = LogIn(ctx, tokenServer(t, "").URL, passwordAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials)

	_, err = LogIn(ctx, "music.example", passwordAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, ErrBadURL)
}

// TestAdd covers adding a server, which keeps only the salted token and its salt in the
// secrets store and records the software the server names, and the adds that store nothing: a
// bad name, a refused password, and a name already taken.
func TestAdd(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := tokenServer(t, "12")

	added, login, err := Add(ctx, db, creds, "Navidrome", server.URL, passwordAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, 12, login.Albums)
	assert.Equal(t, "navidrome", added.Server)
	assert.Equal(t, tokenUser, added.User)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)

	for item, value := range creds.Items() {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is not stored, %s", item)
	}

	_, _, err = Add(ctx, db, creds, "local", server.URL, passwordAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, _, err = Add(ctx, db, creds, "Other", server.URL, passwordAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials)

	_, _, err = Add(ctx, db, creds, "Navidrome", server.URL, passwordAuth(t, tokenPassword), httpx.NewClient())
	require.ErrorIs(t, err, accounts.ErrExists)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "only the first add stored an account")
	assert.Len(t, creds.Items(), 2, "only the first add stored credentials")
}

// TestRelink covers signing in to a Subsonic source again, which keeps its ID and
// stores the new salted token, and a refused password, which changes nothing.
func TestRelink(t *testing.T) {
	t.Parallel()

	db, creds, ctx := openStore(t), secretstest.NewMemory(), t.Context()
	server := tokenServer(t, "")

	added, _, err := Add(ctx, db, creds, "Navidrome", server.URL, passwordAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)

	before := creds.Items()

	_, err = Relink(ctx, db, creds, &added, server.URL, passwordAuth(t, "wrong"), httpx.NewClient())
	require.ErrorIs(t, err, ErrBadCredentials)
	assert.Equal(t, before, creds.Items(), "a refused login stores nothing")

	relinked, err := Relink(ctx, db, creds, &added, server.URL, passwordAuth(t, tokenPassword),
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, added.ID, relinked.ID)
	assert.NotEqual(t, before, creds.Items(), "a new salt and token are stored")
}
