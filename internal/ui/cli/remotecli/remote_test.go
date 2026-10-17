// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestRun covers Run reporting that nothing runs for a data directory, then reaching an
// instance serving on that data directory's socket.
func TestRun(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	called := func(context.Context, Remote) error { return nil }

	require.ErrorIs(t, Run(t.Context(), data, called), ipc.ErrNotRunning)

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	ctrl := ipcmocks.NewMockController(t)
	ctrl.EXPECT().Next(mock.Anything).Return(nil).Once()

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var wg sync.WaitGroup

	srv := ipc.NewServer(ctrl, ipcmocks.NewMockResolver(t), ipcmocks.NewMockConfigurer(t), ipcmocks.NewMockKeeper(t), &log)

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	require.NoError(t, Run(t.Context(), data, func(ctx context.Context, remote Remote) error {
		return remote.Next(ctx)
	}))
}
