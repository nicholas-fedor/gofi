// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errMismatch is a passphrase failure that the fake of the secrets file returns.
var errMismatch = errors.New("the passphrases differ")

// TestHolderOpen covers:
//   - the store opened at startup being kept.
//   - one opened when first needed being kept after it opens.
//   - a store that fails to open being asked again.
//   - a holder with no way to open the store.
func TestHolderOpen(t *testing.T) {
	t.Parallel()

	creds := NewKeyring(time.Second)

	kept := NewHolder(creds, nil, nil)
	got, err := kept.Open(t.Context())
	require.NoError(t, err)
	assert.Same(t, creds, got)

	calls := 0
	later := NewHolder(nil, func(context.Context) (Store, error) {
		calls++
		if calls == 1 {
			return nil, ErrUnavailable
		}

		return creds, nil
	}, nil)

	_, err = later.Open(t.Context())
	require.ErrorIs(t, err, ErrUnavailable)

	for range 2 {
		got, err = later.Open(t.Context())
		require.NoError(t, err)
		assert.Same(t, creds, got)
	}

	assert.Equal(t, 2, calls)

	_, err = NewHolder(nil, nil, nil).Open(t.Context())
	require.ErrorIs(t, err, ErrNotOpen)
}

// TestHolderHeld covers reading the held store without opening one. The holder has none before the
// store opens, and the open store after.
func TestHolderHeld(t *testing.T) {
	t.Parallel()

	creds := NewKeyring(time.Second)
	opens := 0
	holder := NewHolder(nil, func(context.Context) (Store, error) {
		opens++

		return creds, nil
	}, nil)

	assert.Nil(t, holder.Held())
	assert.Zero(t, opens, "reading the held store opens none")

	_, err := holder.Open(t.Context())
	require.NoError(t, err)
	assert.Same(t, creds, holder.Held())
}

// TestHolderCheckSecrets covers the check opening the store once and keeping it, and a holder with
// no way to open the store.
func TestHolderCheckSecrets(t *testing.T) {
	t.Parallel()

	opened := 0
	holder := NewHolder(nil, func(context.Context) (Store, error) {
		opened++

		return NewKeyring(time.Second), nil
	}, nil)

	require.NoError(t, holder.CheckSecrets(t.Context()))
	require.NoError(t, holder.CheckSecrets(t.Context()))
	assert.Equal(t, 1, opened)

	require.ErrorIs(t, NewHolder(nil, nil, nil).CheckSecrets(t.Context()), ErrNotOpen)
}

// TestHolderKeepSecretsFile covers:
//   - keeping credentials in the secrets file, which the holder then hands out in place of a
//     keyring that cannot be reached.
//   - a file that does not open.
//   - a holder with no way to keep the file.
func TestHolderKeepSecretsFile(t *testing.T) {
	t.Parallel()

	file := newFile("secrets.age", nil, FileOptions{WorkFactor: 0})
	tries := 0
	holder := NewHolder(nil, func(context.Context) (Store, error) { return nil, ErrUnavailable },
		func(context.Context, Asker) (Store, error) {
			tries++
			if tries == 1 {
				return nil, errMismatch
			}

			return file, nil
		})
	ctx := t.Context()

	require.ErrorIs(t, holder.CheckSecrets(ctx), ErrUnavailable)
	require.ErrorIs(t, holder.KeepSecretsFile(ctx, nil), errMismatch)
	require.ErrorIs(t, holder.CheckSecrets(ctx), ErrUnavailable, "a file that did not open is not held")
	require.NoError(t, holder.KeepSecretsFile(ctx, nil))
	require.NoError(t, holder.CheckSecrets(ctx), "the flows use the file from now on")

	got, err := holder.Open(ctx)
	require.NoError(t, err)
	assert.Same(t, file, got)

	require.ErrorIs(t, NewHolder(nil, nil, nil).KeepSecretsFile(ctx, nil), ErrNotOpen)
}
