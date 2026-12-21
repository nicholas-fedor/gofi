// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestListNotInSearch covers the source list marking the sources a search of every source leaves
// out. The mark comes after the user column, with or without a user in it. The list leaves the
// other sources as they are.
func TestListNotInSearch(t *testing.T) {
	t.Parallel()

	sess, store, _ := fixture(t)
	ctx := t.Context()

	for _, acct := range []accounts.Account{
		{Kind: accounts.KindSubsonic, Name: "home", URL: "https://music.example", User: "nick", InSearch: true},
		{Kind: accounts.KindSubsonic, Name: "attic", URL: "https://attic.example", User: "nick", InSearch: false},
		{Kind: accounts.KindPlex, Name: "plex", URL: "https://plex.example", User: "", InSearch: false},
	} {
		accountstest.Add(t, sess.Store, store, &acct, map[string]secrets.Secret{"apikey": secrets.New("k")})
	}

	var out bytes.Buffer
	require.NoError(t, listSources(ctx, &out, sess))
	assert.Equal(t, "attic  subsonic  https://attic.example  nick  not in search\n"+
		"home   subsonic  https://music.example  nick\n"+
		"plex   plex      https://plex.example     not in search\n", out.String())
}
