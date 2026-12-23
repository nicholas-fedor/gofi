// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestCloseShownCredentials covers Close reporting a fake's credential and a passphrase that the terminal
// showed at any time. The test runs a shell in place of gofi. It prints the credential, and the terminal
// shows what is typed at the shell's prompt. The shell then prints more than the last 64 KiB that a
// failure report shows, and fails.
func TestCloseShownCredentials(t *testing.T) {
	t.Parallel()

	const later = 100_000

	sb, err := NewSandbox("/bin/sh", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	script := fmt.Sprintf("printf '%s\\n%s'; read -r answer; head -c %d /dev/zero | tr '\\0' x; exit 1",
		subsonictest.Password, SecretsPrompt, later)

	process, err := Launch(t.Context(), sb, &Options{Passphrase: "passphrase-1", Args: []string{"-c", script}})
	require.NoError(t, err)

	err = process.Close()
	require.ErrorIs(t, err, terminal.ErrExited)
	require.ErrorIs(t, err, errLeak)
	require.ErrorContains(t, err, subsonictest.Password+", passphrase-1")
	assert.Less(t, len(err.Error()), later, "the report shows only the end of the output")
}

// TestLaunchPassphrase covers the leak scan looking for a passphrase that was only typed at the prompt.
// The test runs a shell in place of gofi. It hides what is typed, prints the prompt, reads one line, and
// exits.
func TestLaunchPassphrase(t *testing.T) {
	t.Parallel()

	sb, err := NewSandbox("/bin/sh", nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = sb.remove() })

	process, err := Launch(t.Context(), sb, &Options{
		Passphrase: "passphrase-1", Args: []string{"-c", "stty -echo; printf '" + SecretsPrompt + "'; read -r answer"},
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
