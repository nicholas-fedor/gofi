// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package secretstest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestWrongPassphrase covers the failure of a secrets file opened with another passphrase, which
// the secrets store names as a wrong passphrase.
func TestWrongPassphrase(t *testing.T) {
	t.Parallel()

	err := WrongPassphrase(t)
	require.EqualError(t, err, "open with another passphrase: open secrets: wrong passphrase")
	require.EqualError(t, secrets.PassphraseFailure(err), "wrong passphrase")

	other, choice := fileChoice{}, "keyring"
	require.NoError(t, other.SetBackend(t.Context(), choice))

	backend, err := other.Backend(t.Context())
	require.NoError(t, err)
	assert.Equal(t, secrets.BackendFile, backend, "the choice stays the secrets file")
}
