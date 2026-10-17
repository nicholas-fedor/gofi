// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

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

	root := cmd.NewRootCmd(accounts.Connector{})
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// TestAuthInit covers init refusing an unknown backend, and the file backend failing when no
// passphrase can be read. Neither touches the OS keyring.
func TestAuthInit(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	_, err := gofi(t, data, "auth", "init", "--backend", "paper")
	require.ErrorIs(t, err, secrets.ErrUnknownBackend)

	_, err = gofi(t, data, "auth", "init", "--backend", "file")
	require.Error(t, err, "the test's standard input gives no passphrase")

	out, err := gofi(t, data, "config", "get", "secrets.backend")
	require.NoError(t, err)
	assert.Contains(t, out, "keyring", "a failed init leaves the backend alone")
}

// TestAuthStatusWhileRunning covers auth status while gofi runs, which holds the instance lock:
// the status reads the backend the running gofi's settings name, alongside it, and reports the
// secrets file missing without unlocking anything. It leaves the OS keyring alone.
func TestAuthStatusWhileRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	running := ipctest.Serve(t, data, ipcmocks.NewMockKeeper(t))

	_, err := running.Settings.Set(t.Context(), "secrets.backend", []string{secrets.BackendFile})
	require.NoError(t, err)

	out, err := gofi(t, data, "auth", "status")
	require.ErrorIs(t, err, secrets.ErrNoFile)
	assert.Equal(t, "backend  file\nstore    "+running.Dirs.SecretsFile()+" (missing)\n", out)
}
