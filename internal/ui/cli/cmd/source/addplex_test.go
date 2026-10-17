// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// fastPlex returns a sign-in against the fake that polls fast.
//
// Parameters:
//   - fake: the fake Plex.
//   - server: the server to choose, or "".
//
// Returns:
//   - plexLogin: the sign-in.
func fastPlex(fake *plextest.Fake, server string) plexLogin {
	return plexLogin{Server: server, TV: fake.URL(), Poll: time.Millisecond, Wait: 5 * time.Second}
}

// TestPlexLifecycle covers signing in through a PIN approved after two polls, adding the only
// server with its tokens kept in the secrets store, then testing it, a test after the server
// gave gofi a new token, which plex.tv renews for the test alone and which the secrets store does
// not keep, and a test once plex.tv refuses the sign-in naming the commands that link the server
// again.
func TestPlexLifecycle(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 2, [2]int{3, 2})
	sess, store, opts := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addPlex(ctx, &out, sess, "den", fastPlex(fake, ""), opts))
	assert.Contains(t, out.String(), "https://app.plex.tv/auth#?")
	assert.Contains(t, out.String(), "Added den (Plex server Den at "+fake.URL()+").")

	acct, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, plextest.Machine, acct.Extra[plex.ExtraMachine])
	assert.ElementsMatch(t, []string{plex.FieldToken, plex.FieldAccount}, acct.Fields)

	token, err := store.Get(ctx, secrets.Item(acct.ID, plex.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den works (plex).\n", out.String())

	stored := fake.ServerToken()
	lookups := fake.Lookups()

	fake.Expire()
	require.NotEqual(t, stored, fake.ServerToken())

	out.Reset()
	require.NoError(t, testAccount(ctx, &out, sess, "den", opts), "the test renews the refused token")
	assert.Equal(t, "den works (plex).\n", out.String())
	assert.Greater(t, fake.Lookups(), lookups, "the renewal asked plex.tv")

	kept, err := store.Get(ctx, secrets.Item(acct.ID, plex.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, stored, kept.Reveal(), "the test keeps no renewed token")

	fake.Revoke()

	err = testAccount(ctx, &out, sess, "den", opts)
	require.ErrorIs(t, err, plex.ErrSignedOut)
	assert.Contains(t, err.Error(),
		"signed out of plex.tv (run gofi source remove den, then gofi source add plex den)")
}

// TestAddPlexRefusals covers an unknown server name, a sign-in nobody approves, and an
// unavailable secrets store.
func TestAddPlexRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var out bytes.Buffer

	fake := plextest.New(t, 0, [2]int{1, 0})
	sess, store, opts := fixture(t)
	require.ErrorIs(t, addPlex(ctx, &out, sess, "den", fastPlex(fake, "Attic"), opts), plex.ErrNoServer)
	require.NoError(t, addPlex(ctx, &out, sess, "named", fastPlex(fake, "den"), opts), "names match in any case")

	slow := plextest.New(t, 1000, [2]int{1, 0})
	login := fastPlex(slow, "")
	login.Wait = 20 * time.Millisecond
	require.ErrorIs(t, addPlex(ctx, &out, sess, "slow", login, opts), errNotApproved)

	store.SetDown(true)
	require.ErrorIs(t, addPlex(ctx, &out, sess, "down", fastPlex(fake, ""), opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
