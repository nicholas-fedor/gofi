// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secretstest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestMemory covers storing, reading, and deleting items, each call one write, and a call with no
// items writing nothing. It also covers each call failing while the store is down.
func TestMemory(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := NewMemory()

	require.NoError(t, store.Check(ctx))
	require.NoError(t, store.Set(ctx, map[string]secrets.Secret{"a": secrets.New("1"), "b": secrets.New("2")}))

	got, err := store.Get(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, "1", got.Reveal())
	assert.Len(t, store.Items(), 2)

	require.NoError(t, store.Delete(ctx, "a", "b"))
	require.NoError(t, store.Set(ctx, nil))
	require.NoError(t, store.Delete(ctx))
	assert.Equal(t, 2, store.Writes(), "a call with no items writes nothing")

	_, err = store.Get(ctx, "a")
	require.ErrorIs(t, err, secrets.ErrNotFound)

	store.SetDown(true)
	require.ErrorIs(t, store.Check(ctx), secrets.ErrUnavailable)
	require.ErrorIs(t, store.Set(ctx, map[string]secrets.Secret{"a": secrets.New("1")}), secrets.ErrUnavailable)
	require.ErrorIs(t, store.Delete(ctx, "a"), secrets.ErrUnavailable)

	_, err = store.Get(ctx, "a")
	require.ErrorIs(t, err, secrets.ErrUnavailable)
}
