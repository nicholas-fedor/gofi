// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accountstest

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestAdd covers storing an account in search with its credentials, and one left out of search
// with none. Each keeps the details it was given, and its credentials are in the secrets store.
func TestAdd(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()

	home := Add(t, db, creds, &accounts.Account{
		Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", Server: "navidrome",
		Extra: map[string]string{"note": "kept"}, InSearch: true,
	}, map[string]secrets.Secret{"apikey": secrets.New("k")})
	attic := Add(t, db, nil, &accounts.Account{
		Kind: accounts.KindYouTube, Name: "attic", URL: "https://www.youtube.com", InSearch: false,
	}, nil)

	all, err := accounts.List(t.Context(), db)
	require.NoError(t, err)
	require.Len(t, all, 2)

	assert.Equal(t, attic.ID, all[0].ID)
	assert.False(t, all[0].InSearch)
	assert.Equal(t, home.ID, all[1].ID)
	assert.Equal(t, []string{"apikey"}, home.Fields)
	assert.Equal(t, "navidrome", home.Server)
	assert.Equal(t, map[string]string{"note": "kept"}, home.Extra)
	assert.True(t, home.InSearch)

	key, err := creds.Get(t.Context(), secrets.Item(home.ID, "apikey"))
	require.NoError(t, err)
	assert.Equal(t, "k", key.Reveal())
}
