// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/instance"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// TestWithOwner covers a command run with whatever owns the data directory: a session of its own
// without a running gofi, which it closes afterwards so the lock is free again, the running gofi
// while one serves the directory's socket, and the lock's error for a gofi that holds the lock
// without serving the socket.
func TestWithOwner(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	never := func(context.Context, *ipc.Client) error {
		t.Error("no gofi runs")

		return nil
	}
	alone := func(_ context.Context, sess *session.Session) error {
		_, err := sess.Settings.Set(ctx, "search.local", []string{"false"})

		return err
	}

	data := t.TempDir()
	require.NoError(t, WithOwner(ctx, data, never, alone))

	sess, err := session.Open(ctx, data)
	require.NoError(t, err, "the command's session let go of the lock")

	on, err := sess.Settings.Bool(ctx, "search.local")
	require.NoError(t, err)
	assert.False(t, on)

	err = WithOwner(ctx, data, never, func(context.Context, *session.Session) error { return nil })
	require.ErrorIs(t, err, instance.ErrAlreadyRunning)
	require.NoError(t, sess.Close())

	running := t.TempDir()
	keeper := ipcmocks.NewMockKeeper(t)
	keeper.EXPECT().SetInSearch(mock.Anything, "local", true).Return("local", nil).Once()

	ipctest.Serve(t, running, keeper)

	err = WithOwner(ctx, running,
		func(ctx context.Context, client *ipc.Client) error {
			_, callErr := client.SetInSearch(ctx, "local", true)

			return callErr
		},
		func(context.Context, *session.Session) error {
			t.Error("the running gofi owns the directory")

			return nil
		},
	)
	require.NoError(t, err)
}
