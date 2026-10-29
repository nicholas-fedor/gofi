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
	"github.com/nicholas-fedor/gofi/internal/store"
)

// The account the token server accepts.
const (
	// tokenUser is the user name.
	tokenUser = "nick"
	// tokenPassword is the password the token is made from.
	tokenPassword = "correct horse"
)

// tokenServer is a fake Navidrome that takes a salted token made from the password correct
// horse and answers pings. It counts its albums in the header Navidrome sends the total in,
// unless total is empty. It is closed when the test ends.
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

// passwordAuth returns the credentials of nick made from password.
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

// TestLogIn covers a login that reads the server's software and its album count, and one
// whose server counts nothing. It also covers the ways it fails: a refused password and an
// address that is not http or https.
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
