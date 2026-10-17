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
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// TestEditJellyfin covers editing a Jellyfin server: a new address keeps the token, which the
// server at the new address accepts, and a new sign-in by password or Quick Connect replaces
// the token and keeps the device the server knows gofi by.
func TestEditJellyfin(t *testing.T) {
	t.Parallel()

	first, second := fakeJellyfin(t, true), fakeJellyfin(t, true)
	sess, store, opts := fixture(t, password, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addJellyfin(ctx, &out, sess, "den", first.URL, nickLogin(), opts))

	added, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)

	require.NoError(t, store.Set(ctx, secrets.Item(added.ID, jellyfin.FieldToken), secrets.New("old")))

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
	require.NoError(t, editSource(ctx, &out, sess, "den", &edit{QuickConnect: true, Poll: time.Millisecond}, opts))
	assert.Contains(t, out.String(), "482193")

	found, err = accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, added.Extra[jellyfin.ExtraDevice], found.Extra[jellyfin.ExtraDevice],
		"a new sign-in keeps the device")
	assert.Len(t, store.Items(), 1, "only the token is stored")
}
