// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
)

// TestEditSubsonic covers editing a Subsonic server. A new address keeps the stored token. A new
// password stores a new salted token and never the password. A rename keeps the source's ID and
// key, so its queued songs stay its own.
func TestEditSubsonic(t *testing.T) {
	t.Parallel()

	first, second := navidrome(t), navidrome(t)
	sess, store, opts := fixture(t, password, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addSubsonic(ctx, &out, sess, "home", first.URL, sourceflags.AddFlags{User: "nick", APIKey: false}, opts))

	added, err := accounts.Find(ctx, sess.Store, "home")
	require.NoError(t, err)

	before := store.Items()

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "home", &edit{URL: second.URL}, opts))
	assert.Equal(t, "Updated home (nick at "+second.URL+").\n", out.String())
	assert.Equal(t, before, store.Items(), "a new address keeps the token")

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "home", &edit{Password: true}, opts))
	assert.Equal(t, "Updated home (nick at "+second.URL+").\n", out.String())
	assert.NotEqual(t, before, store.Items(), "a new password stores a new token")

	for item, value := range store.Items() {
		assert.NotEqual(t, password, value.Reveal(), "the password is not stored, %s", item)
	}

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "home", &edit{Name: "den"}, opts))
	assert.Equal(t, "Renamed home to den.\n", out.String())

	renamed, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, added.ID, renamed.ID)
	assert.Equal(t, added.Key(), renamed.Key())
	assert.Equal(t, second.URL, renamed.URL)

	_, err = accounts.Find(ctx, sess.Store, "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestEditJellyfin covers editing a Jellyfin server. A new address keeps the token, which the
// server at the new address accepts. A new sign-in by password or Quick Connect replaces the
// token and keeps the device the server knows gofi by.
func TestEditJellyfin(t *testing.T) {
	t.Parallel()

	first, second := fakeJellyfin(t, true), fakeJellyfin(t, true)
	sess, store, opts := fixture(t, password, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addJellyfin(ctx, &out, sess, "den", first.URL, nickLogin(), opts))

	added, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)

	require.NoError(t, store.Set(ctx, map[string]secrets.Secret{secrets.Item(added.ID, jellyfin.FieldToken): secrets.New("old")}))

	out.Reset()

	err = editSource(ctx, &out, sess, "den", &edit{URL: second.URL}, opts)
	require.Error(t, err, "the new address refuses a token it never gave")

	found, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, first.URL, found.URL, "a refused token changes nothing")

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "den", &edit{URL: second.URL, Password: true}, opts))
	assert.Equal(t, "Updated den (nick at "+second.URL+").\n", out.String())

	token, err := store.Get(ctx, secrets.Item(added.ID, jellyfin.FieldToken))
	require.NoError(t, err)
	assert.Equal(t, jellyfinToken, token.Reveal())

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "den", &edit{URL: first.URL}, opts))
	assert.Equal(t, "Updated den (nick at "+first.URL+").\n", out.String(), "a new address keeps the token")

	out.Reset()
	require.NoError(t, editSource(ctx, &out, sess, "den", &edit{QuickConnect: true}, opts))
	assert.Contains(t, out.String(), "482193")

	found, err = accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, added.Extra[jellyfin.ExtraDevice], found.Extra[jellyfin.ExtraDevice],
		"a new sign-in keeps the device")
	assert.Len(t, store.Items(), 1, "only the token is stored")
}
