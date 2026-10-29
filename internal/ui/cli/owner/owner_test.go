// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	accountsmocks "github.com/nicholas-fedor/gofi/internal/source/accounts/mocks"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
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

	data := t.TempDir()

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

// TestLocking covers a locking command holding the lock for its length. It also covers a gofi
// that holds the lock, which gives the refusal when there is one and the lock's error otherwise.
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

// TestThrough covers a command run with whatever owns the data directory:
//   - a session of its own without a running gofi, which it closes afterwards so the lock is
//     free again.
//   - the running gofi while one serves the directory's socket.
//   - the lock's error for a gofi that holds the lock without serving the socket.
func TestThrough(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	remote := func(client *ipc.Client) accounts.Picker { return accounts.Remote{Client: client} }
	local := func(_ context.Context, sess *session.Session) accounts.Picker {
		return accounts.NewStorePicker(sess.Store, sess.Settings)
	}
	leave := func(ctx context.Context, picker accounts.Picker) error {
		_, err := picker.SetInSearch(ctx, "local", false)

		return err
	}

	data := t.TempDir()
	require.NoError(t, Through(ctx, data, remote, local, leave))

	sess, err := session.Open(ctx, data)
	require.NoError(t, err, "the command's session let go of the lock")

	on, err := settings.Get(ctx, sess.Settings, settings.SearchLocal)
	require.NoError(t, err)
	assert.False(t, on)

	err = Through(ctx, data, remote, local, leave)
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	require.NoError(t, sess.Close())

	running := t.TempDir()
	picker := accountsmocks.NewMockPicker(t)
	picker.EXPECT().SetInSearch(mock.Anything, "local", true).Return("local", nil).Once()

	ipctest.ServeSearch(t, running, picker)

	err = Through(ctx, running, remote,
		func(context.Context, *session.Session) accounts.Picker {
			t.Error("the running gofi owns the directory")

			return nil
		},
		func(ctx context.Context, picker accounts.Picker) error {
			_, callErr := picker.SetInSearch(ctx, "local", true)

			return callErr
		},
	)
	require.NoError(t, err)
}

// TestRunning covers a command that needs the running gofi: refused with [ipc.ErrNotRunning]
// when none runs, and run with it while one serves the data directory's socket.
func TestRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	err := Running(ctx, t.TempDir(), func(context.Context, *ipc.Client) error {
		t.Error("no gofi runs")

		return nil
	})
	require.ErrorIs(t, err, ipc.ErrNotRunning)

	running := t.TempDir()
	picker := accountsmocks.NewMockPicker(t)
	picker.EXPECT().SetInSearch(mock.Anything, "local", false).Return("local", nil).Once()

	ipctest.ServeSearch(t, running, picker)

	require.NoError(t, Running(ctx, running, func(ctx context.Context, client *ipc.Client) error {
		_, callErr := accounts.Remote{Client: client}.SetInSearch(ctx, "local", false)

		return callErr
	}))
}

// TestDial covers no gofi running, which is no client and [ipc.ErrNotRunning].
func TestDial(t *testing.T) {
	t.Parallel()

	client, err := Dial(t.Context(), t.TempDir())
	require.ErrorIs(t, err, ipc.ErrNotRunning)
	assert.Nil(t, client)
}
