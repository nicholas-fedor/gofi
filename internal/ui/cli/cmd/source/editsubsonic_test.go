// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestEditSubsonic covers editing a Subsonic server: a new address keeps the stored token, a
// new password stores a new salted token and never the password, and a rename keeps the
// source's ID and key, so its queued songs stay its own.
func TestEditSubsonic(t *testing.T) {
	t.Parallel()

	first, second := navidrome(t), navidrome(t)
	sess, store, opts := fixture(t, password, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, addSubsonic(ctx, &out, sess, "home", first.URL, subsonicLogin{User: "nick", APIKey: false}, opts))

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
