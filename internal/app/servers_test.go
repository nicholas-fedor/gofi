// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"net/http"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// recorder collects registered sources by key.
type recorder map[string]source.Player

// counter is an HTTP transport that counts the requests it is asked to send, and sends none.
type counter struct {
	// sent counts the requests.
	sent atomic.Int64
}

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - player: the source's player.
func (r recorder) Register(name string, player source.Player) {
	r[name] = player
}

// RoundTrip counts a request and fails it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: nil.
//   - error: [http.ErrUseLastResponse], as no request should be sent.
func (c *counter) RoundTrip(req *http.Request) (*http.Response, error) {
	c.sent.Add(1)

	if req.Body != nil {
		_ = req.Body.Close()
	}

	return nil, http.ErrUseLastResponse
}

// TestServers covers the opener of every music server kind: an account of each kind comes back
// in name order with its server, or for a Jellyfin account without its user, the missing
// details rather than an unknown kind. The servers that build register their playback sources
// under their keys, and no server is contacted.
func TestServers(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	add := func(acct *accounts.Account, fields map[string]secrets.Secret) accounts.Account {
		added, addErr := accounts.Add(ctx, db, creds, acct, fields)
		require.NoError(t, addErr)

		return added
	}

	home := add(&accounts.Account{
		Kind: accounts.KindSubsonic, Name: "home", URL: "http://music.invalid", Server: "navidrome",
	}, map[string]secrets.Secret{"apikey": secrets.New("key")})
	add(&accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: "http://jellyfin.invalid",
		Extra: map[string]string{jellyfin.ExtraDevice: "device-1"},
	}, map[string]secrets.Secret{jellyfin.FieldToken: secrets.New("tok")})
	attic := add(&accounts.Account{
		Kind: accounts.KindPlex, Name: "attic", URL: "http://plex.invalid:32400", Server: accounts.KindPlex,
		Extra: map[string]string{plex.ExtraClient: "client-1", plex.ExtraMachine: "machine-1"},
	}, map[string]secrets.Secret{plex.FieldToken: secrets.New("t"), plex.FieldAccount: secrets.New("a")})

	count := &counter{sent: atomic.Int64{}}
	client := httpx.NewClient()
	client.Transport = count
	registered := recorder{}

	conns, err := accounts.NewConnector(kinds(new(e2eenv.Read()), nil, nil)).Register(ctx, db, creds, registered, client)
	require.NoError(t, err)
	require.Len(t, conns, 3)

	assert.Equal(t, []string{"attic", "den", "home"}, []string{conns[0].Name, conns[1].Name, conns[2].Name})
	require.NoError(t, conns[0].Err)
	require.ErrorIs(t, conns[1].Err, accounts.ErrMissingDetails, "den has no user ID")
	require.NoError(t, conns[2].Err)

	assert.Len(t, registered, 2)
	assert.Contains(t, registered, "plex:"+strconv.FormatInt(attic.ID, 10))
	assert.Contains(t, registered, "subsonic:"+strconv.FormatInt(home.ID, 10))
	assert.Zero(t, count.sent.Load(), "connecting sends no request")
}
