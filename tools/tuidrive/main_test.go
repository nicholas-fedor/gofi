// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDriveFakeServerIsClean covers a run with the fake Subsonic server: gofi starts with the
// server's credentials in its secrets file and quits on the commands, and the leak scan at the
// end finds nothing, since the passphrase that locks the file is new on every run and so matches
// no other text in the sandbox, such as its path or the fake's own answers.
func TestDriveFakeServerIsClean(t *testing.T) {
	t.Parallel()

	commands := filepath.Join(t.TempDir(), "commands")
	require.NoError(t, os.WriteFile(commands, []byte("sleep 1s\nkeys q\n"), 0o600))

	cfg := config{
		binary: "", input: commands, subsonic: "Navidrome", width: 80, height: 24, library: true, keep: false,
	}
	require.NoError(t, drive(t.Context(), &cfg))
}
