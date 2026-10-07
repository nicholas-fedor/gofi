// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secrets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOpen covers each backend name opening its store and an unknown name failing rather than
// falling back.
func TestOpen(t *testing.T) {
	t.Parallel()

	store, err := Open(BackendKeyring, "", nil)
	require.NoError(t, err)
	assert.IsType(t, &Keyring{}, store)

	store, err = Open(BackendFile, "/x/secrets.age", nil)
	require.NoError(t, err)
	assert.IsType(t, &File{}, store)

	_, err = Open("plaintext", "", nil)
	require.ErrorIs(t, err, ErrUnknownBackend)
}
