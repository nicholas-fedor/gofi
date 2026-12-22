// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"errors"
	"os"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
)

// errRefused is the refusal the locking tests give.
var errRefused = errors.New("quit gofi first")

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// command returns gofi's tree down to playlist show, with show's run function.
//
// Parameters:
//   - run: show's run function.
//
// Returns:
//   - *cobra.Command: the root.
func command(run func(*cobra.Command, []string) error) *cobra.Command {
	root := &cobra.Command{Use: "gofi"}
	parent := &cobra.Command{Use: "playlist"}
	show := &cobra.Command{Use: "show", RunE: run}

	parent.AddCommand(show)
	root.AddCommand(parent)
	root.SetArgs([]string{"playlist", "show", "Mix"})

	return root
}

// TestReading covers a reading command beside a gofi that holds the lock. The command gets its
// arguments and a read-only session. The test also covers an open failure named for the top
// command.
func TestReading(t *testing.T) {
	t.Parallel()

	data := storetest.DataDir(t)

	held, err := session.Open(t.Context(), data)
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Close() })

	var got []string

	err = command(Reading(&root.Flags{DataDir: data}, func(_ *cobra.Command, args []string, sess *session.Session) error {
		got = args

		assert.NotNil(t, sess.Store)

		return nil
	})).ExecuteContext(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"Mix"}, got)

	file := data + "/file"
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	err = command(Reading(&root.Flags{DataDir: file}, func(*cobra.Command, []string, *session.Session) error {
		return nil
	})).ExecuteContext(t.Context())
	require.ErrorContains(t, err, "playlist: ")
}

// TestLocking covers a locking command holding the lock for its length, and a gofi that holds the
// lock. It gives the refusal when there is one and the lock's error otherwise.
func TestLocking(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	flags := &root.Flags{DataDir: data}

	err := command(Locking(flags, errRefused, func(cmd *cobra.Command, _ []string, _ *session.Session) error {
		_, openErr := session.Open(cmd.Context(), data)
		require.ErrorIs(t, openErr, instance.ErrAlreadyRunning, "the command holds the lock")

		return nil
	})).ExecuteContext(t.Context())
	require.NoError(t, err)

	held, err := session.Open(t.Context(), data)
	require.NoError(t, err, "the command let go of the lock")
	t.Cleanup(func() { _ = held.Close() })

	never := func(*cobra.Command, []string, *session.Session) error {
		t.Error("gofi holds the lock")

		return nil
	}

	err = command(Locking(flags, errRefused, never)).ExecuteContext(t.Context())
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, errRefused.Error(), err.Error(), "the refusal is the whole message")

	err = command(Locking(flags, nil, never)).ExecuteContext(t.Context())
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	require.ErrorContains(t, err, "playlist: ")
}
