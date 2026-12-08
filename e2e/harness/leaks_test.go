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
//   - it finds a credential in any file of a sandbox, nested or not, a fake's token prefix among
//     them.
//   - it finds nothing in a clean sandbox.
//   - the check that Close runs lists each leak.
func TestLeaks(t *testing.T) {
	t.Parallel()

	sb, err := NewSandbox("gofi", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.Remove() })

	require.NoError(t, sb.checkLeaks("passphrase-1"), "a clean sandbox")

	logFile := filepath.Join(sb.State, binaryName, "gofi.log")
	notes := filepath.Join(sb.Home, "notes")

	require.NoError(t, os.MkdirAll(filepath.Dir(logFile), dirMode))
	require.NoError(t, os.WriteFile(logFile, []byte(`{"token":"server-token-1"}`), fileMode))
	require.NoError(t, os.WriteFile(notes, []byte("passphrase-1"), fileMode))

	found, err := sb.Leaks("server-token-", "passphrase-1", "", "absent-value")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{logFile + " holds server-token-", notes + " holds passphrase-1"}, found)

	err = sb.checkLeaks("passphrase-1")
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

	t.Cleanup(func() { _ = sb.Remove() })

	for _, value := range []string{"e2e", filepath.Base(sb.Root)} {
		found, err := sb.Leaks(value)
		require.ErrorIs(t, err, errAmbiguousCredential, value)
		assert.Nil(t, found, value)

		require.ErrorIs(t, sb.checkLeaks(value), errAmbiguousCredential, value)
	}
}
