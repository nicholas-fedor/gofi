// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestCheckKeyring covers the keyring check in three cases:
//   - a keyring that answers passes with the name of the OS's store as its detail.
//   - a keyring that does not answer fails with the cause and the way to the encrypted file.
//   - the encrypted file chosen leaves the keyring alone.
func TestCheckKeyring(t *testing.T) {
	t.Parallel()

	answers := func(context.Context) error { return nil }
	down := func(context.Context) error {
		return fmt.Errorf("%w: no session bus", secrets.ErrUnavailable)
	}

	check := checkKeyring(t.Context(), answers, secrets.BackendKeyring)
	require.NoError(t, check.Err)
	assert.Equal(t, "keyring", check.Name)
	assert.Equal(t, keyringName(runtime.GOOS), check.Detail)

	check = checkKeyring(t.Context(), down, secrets.BackendKeyring)
	require.ErrorIs(t, check.Err, secrets.ErrUnavailable)
	assert.Contains(t, check.Err.Error(), keyringName(runtime.GOOS))
	assert.Contains(t, check.Err.Error(), "gofi auth init --backend file")

	untouched := func(context.Context) error {
		t.Error("the keyring is probed while the encrypted file holds the credentials")

		return nil
	}

	check = checkKeyring(t.Context(), untouched, secrets.BackendFile)
	require.NoError(t, check.Err)
	assert.Empty(t, check.Warn)
	assert.Contains(t, check.Detail, "encrypted file")
}

// TestCheckKeyringTimeout covers a keyring that never answers, such as one waiting on an unlock
// prompt nobody sees, which the check gives up on once the keyring timeout passes.
func TestCheckKeyringTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		hangs := func(ctx context.Context) error {
			<-ctx.Done()

			return fmt.Errorf("%w: keyring did not answer: %w", secrets.ErrUnavailable, context.Cause(ctx))
		}

		check := checkKeyring(t.Context(), hangs, secrets.BackendKeyring)
		require.ErrorIs(t, check.Err, context.DeadlineExceeded)
	})
}

// TestKeyringName covers the name of each system's keyring.
func TestKeyringName(t *testing.T) {
	t.Parallel()

	for goos, want := range map[string]string{
		"linux":   "Secret Service on the session bus",
		"darwin":  "macOS Keychain",
		"windows": "Windows Credential Manager",
		"plan9":   "OS keyring",
	} {
		assert.Equal(t, want, keyringName(goos), goos)
	}
}
