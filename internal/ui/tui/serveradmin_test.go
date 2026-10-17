// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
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
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// registered collects the playback sources the admin registers, by key.
type registered map[string]sources.Source

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - src: the source.
func (r registered) Register(name string, src sources.Source) {
	r[name] = src
}

// navidromeFake is a fake Navidrome 0.58 that takes nick's salted token made from the board's
// password, and counts 2,104 albums. It is closed when the test ends.
func navidromeFake(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		sum := md5.Sum([]byte(designtest.BoardPassword + query.Get("s")))

		w.Header().Set("Content-Type", "application/json")

		if query.Get("u") != "nick" || query.Get("t") != hex.EncodeToString(sum[:]) {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		if strings.HasPrefix(r.URL.Path, "/rest/getAlbumList2") {
			w.Header().Set("X-Total-Count", "2104")
		}

		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.58","openSubsonic":true}}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// serverAdmin returns an admin over a fresh database whose secrets store opens through open,
// with the playback sources it registers.
func serverAdmin(
	t *testing.T, open func(ctx context.Context) (secrets.Store, error),
) (*accountAdmin, *store.Store, registered) {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	sources := registered{}
	admin := newAccountAdmin(&adminDeps{
		creds: nil, open: open, registry: sources, connector: testConnector(), http: httpx.NewClient(), queue: nil, db: db,
		cfg: settings.New(db, settings.Builtin()), plexTV: "",
	})

	return admin, db, sources
}

// TestAccountAdminTestSubsonic covers a test, which logs in and reports the server without
// opening the secrets store or storing anything, and a refused password.
func TestAccountAdminTestSubsonic(t *testing.T) {
	t.Parallel()

	server := navidromeFake(t)
	admin, db, _ := serverAdmin(t, nil)
	login, err := admin.TestSubsonic(t.Context(), server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Software.Type)
	assert.Equal(t, menuServerCount, login.Albums)

	_, err = admin.TestSubsonic(t.Context(), server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	all, err := accounts.List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestAccountAdminAddSubsonic covers adding the same software twice, which opens the secrets
// store the first time only, names the servers Navidrome and Navidrome-2, keeps their salted
// tokens and never the password, and registers both playback sources under their keys.
func TestAccountAdminAddSubsonic(t *testing.T) {
	t.Parallel()

	server := navidromeFake(t)
	creds := secretstest.NewMemory()
	opens := 0

	admin, _, sources := serverAdmin(t, func(context.Context) (secrets.Store, error) {
		opens++

		return creds, nil
	})
	first, login, err := admin.AddSubsonic(t.Context(), server.URL, "nick", boardSecret())
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, "Navidrome", first.Acct.Name)
	assert.Equal(t, menuServerCount, login.Albums)
	assert.NotNil(t, first.Server)

	second, _, err := admin.AddSubsonic(t.Context(), server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Acct.Name)

	assert.Equal(t, 1, opens)
	assert.Len(t, sources, 2)
	assert.Contains(t, sources, "navidrome:1")
	assert.Contains(t, sources, "navidrome:2")

	for item, value := range creds.Items() {
		assert.NotEqual(t, designtest.BoardPassword, value.Reveal(), "the password is not stored, %s", item)
	}
}

// TestAccountAdminAddSubsonicFails covers the adds that store nothing: no secrets store, which
// fails closed, and a refused password.
func TestAccountAdminAddSubsonicFails(t *testing.T) {
	t.Parallel()

	server := navidromeFake(t)
	closed, _, _ := serverAdmin(t, nil)
	_, _, err := closed.AddSubsonic(t.Context(), server.URL, "nick", boardSecret())
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	creds := secretstest.NewMemory()
	admin, db, sources := serverAdmin(t, func(context.Context) (secrets.Store, error) { return creds, nil })

	_, _, err = admin.AddSubsonic(t.Context(), server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	all, err := accounts.List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, creds.Items())
	assert.Empty(t, sources)
}

// TestSecretsHolder covers the store opened at startup being kept, one opened when first needed
// being kept after it opens, and a store that fails to open being asked again.
func TestSecretsHolder(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()

	kept := newSecretsHolder(creds, nil)
	got, err := kept.get(t.Context())
	require.NoError(t, err)
	assert.Same(t, creds, got)

	calls := 0
	later := newSecretsHolder(nil, func(context.Context) (secrets.Store, error) {
		calls++
		if calls == 1 {
			return nil, secrets.ErrUnavailable
		}

		return creds, nil
	})

	_, err = later.get(t.Context())
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	for range 2 {
		got, err = later.get(t.Context())
		require.NoError(t, err)
		assert.Same(t, creds, got)
	}

	assert.Equal(t, 2, calls)
}

// TestServerName covers naming a server after its software, kept to what a source name allows,
// and the fallback for software that leaves nothing or names the local files.
func TestServerName(t *testing.T) {
	t.Parallel()

	for software, want := range map[string]string{
		"navidrome":         "Navidrome",
		"Airsonic Advanced": "Airsonic-Advanced",
		"gonic/0.16":        "Gonic0.16",
		"":                  subsonicName,
		"Ñandú":             "And",
		"_.":                subsonicName,
		"local":             subsonicName,
	} {
		assert.Equal(t, want, serverName(software, subsonicName), software)
	}
}
