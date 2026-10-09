// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
)

// gofi runs the root command with args against a data directory.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//   - args: the command line after the data directory flag.
//
// Returns:
//   - string: what the command wrote.
//   - error: the command's failure.
func gofi(t *testing.T, data string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := cmd.NewRootCmd()
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// TestSourceCommands covers listing no sources, naming one that does not exist, adding one
// without a user, and asking for a sync, which only shows the help, since no such command
// exists. None of them reach a server or the OS keyring.
func TestSourceCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	out, err := gofi(t, data, "source", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "No sources yet")

	_, err = gofi(t, data, "source", "test", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "remove", "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	_, err = gofi(t, data, "source", "add", "subsonic", "home", "https://music.example")
	require.ErrorIs(t, err, sourcecli.ErrNoUser)

	out, err = gofi(t, data, "source", "sync")
	require.NoError(t, err, "a parent command answers an unknown subcommand with its help")
	assert.Contains(t, out, "remove")
	assert.NotContains(t, out, "sync")
}
