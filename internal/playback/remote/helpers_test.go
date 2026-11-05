// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// rig is a [Remote] of a server that serves the playback methods over mocks.
type rig struct {
	// remote calls the server.
	remote Remote
	// ctrl is the controller mock.
	ctrl *mocks.MockController
	// folders is the mock that turns files and folders into files.
	folders *mocks.MockFolderExpander
	// paths is the mock that turns paths into items.
	paths *mocks.MockPathResolver
	// stations is the mock that turns a station's name into its item.
	stations *mocks.MockStationResolver
	// links is the mock that reads what links name.
	links *mocks.MockLinkResolver
}

// errRefused is the error the mocks return to test error handling.
var errRefused = errors.New("refused")

// newRig serves the playback methods over mocks on a socket until the test ends, and returns a
// [Remote] connected to it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig: the remote and the mocks.
func newRig(t *testing.T) *rig {
	t.Helper()

	r := &rig{
		ctrl: mocks.NewMockController(t), folders: mocks.NewMockFolderExpander(t), paths: mocks.NewMockPathResolver(t),
		stations: mocks.NewMockStationResolver(t), links: mocks.NewMockLinkResolver(t),
	}
	deps := Deps{Ctrl: r.ctrl, Folders: r.folders, Paths: r.paths, Stations: r.stations, Links: r.links}

	path := filepath.Join(t.TempDir(), "s")
	ln, err := ipc.Listen(t.Context(), path)
	require.NoError(t, err)

	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{Log: &log})
	Serve(srv, deps)

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	client, err := ipc.Dial(t.Context(), path)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = client.Close()
		cancel()
		wg.Wait()
	})

	r.remote = Remote{Client: client}

	return r
}
