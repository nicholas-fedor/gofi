// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLaunchPassphrase covers the leak scan looking for a passphrase that was only typed at the prompt.
// The test runs a shell in place of gofi, which prints the prompt, reads one line, and exits.
func TestLaunchPassphrase(t *testing.T) {
	t.Parallel()

	sb, err := NewSandbox("/bin/sh", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	process, err := Launch(t.Context(), sb, &Options{
		Passphrase: "passphrase-1", Args: []string{"-c", "printf '" + passphrasePrompt + "'; read -r answer"},
	})
	require.NoError(t, err)
	require.NoError(t, process.Close())
	require.NoError(t, sb.CheckLeaks(), "a clean sandbox")

	notes := filepath.Join(sb.Home, "notes")
	require.NoError(t, os.WriteFile(notes, []byte("passphrase-1"), fileMode))

	err = sb.CheckLeaks()
	require.ErrorIs(t, err, errLeak)
	require.ErrorContains(t, err, notes+" holds passphrase-1")
}
