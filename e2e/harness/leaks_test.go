// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLeaks covers the leak scan:
//   - it finds a credential in any file of a sandbox, nested or not, and by a fake's token prefix.
//   - it finds nothing in a clean sandbox.
//   - the check for the fakes' credentials and the secrets file's passphrase lists each leak.
func TestLeaks(t *testing.T) {
	t.Parallel()

	sb, err := NewSandbox("gofi", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	// InitSecrets runs no gofi for a secrets file that is there already.
	require.NoError(t, os.MkdirAll(sb.Data, dirMode))
	require.NoError(t, os.WriteFile(filepath.Join(sb.Data, "secrets.age"), nil, fileMode))
	require.NoError(t, sb.InitSecrets(t.Context(), "passphrase-1"))

	require.NoError(t, sb.CheckLeaks(), "a clean sandbox")

	logFile := filepath.Join(sb.State, binaryName, "gofi.log")
	notes := filepath.Join(sb.Home, "notes")

	require.NoError(t, os.MkdirAll(filepath.Dir(logFile), dirMode))
	require.NoError(t, os.WriteFile(logFile, []byte(`{"token":"server-token-1"}`), fileMode))
	require.NoError(t, os.WriteFile(notes, []byte("passphrase-1"), fileMode))

	found, err := sb.Leaks("server-token-", "passphrase-1", "", "absent-value")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{logFile + " holds server-token-", notes + " holds passphrase-1"}, found)

	err = sb.CheckLeaks()
	require.ErrorIs(t, err, errLeak)
	assert.Contains(t, err.Error(), logFile)
	assert.Contains(t, err.Error(), notes)
}

// TestLeaksRefuseAmbiguousCredentials covers the credentials the scan refuses before it looks,
// since they would match text that is no credential:
//   - one too short, such as "e2e", which the sandbox's path and the fakes' answers hold.
//   - one the sandbox's path holds.
func TestLeaksRefuseAmbiguousCredentials(t *testing.T) {
	t.Parallel()

	sb, err := NewSandbox("gofi", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	for _, value := range []string{"e2e", filepath.Base(sb.Root)} {
		found, err := sb.Leaks(value)
		require.ErrorIs(t, err, errAmbiguousCredential, value)
		assert.Nil(t, found, value)
	}
}
