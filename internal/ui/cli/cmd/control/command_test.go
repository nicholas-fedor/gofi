// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// errWrite is the error failWriter returns.
var errWrite = errors.New("write refused")

// failWriter refuses every write, to cover write failures.
type failWriter struct{}

// Write refuses the write.
//
// Returns:
//   - int: zero.
//   - error: errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// designStatus returns the state of a paused queue of two entries, the second one current.
//
// Returns:
//   - ipc.Status: the state.
func designStatus() ipc.Status {
	queue := designQueue()

	return ipc.Status{
		Status: "paused", Repeat: "all", Error: "", Entry: &queue.Entries[1],
		Version: 4, QueueVersion: 2, Current: 10, PositionMs: 61000, DurationMs: 3725000, QueueLength: 2,
		Volume: 0.7, Shuffle: true,
	}
}

// designQueue returns the queue of designStatus.
//
// Returns:
//   - ipc.QueuePage: the queue.
func designQueue() ipc.QueuePage {
	return ipc.QueuePage{
		Entries: []ipc.Entry{
			{
				Source: "local", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine",
				ID: 9, DurationMs: 379000, Year: 1998,
			},
			{Source: "local", Title: "untitled", Artist: "", Album: "", ID: 10, DurationMs: 3725000, Year: 0},
		},
		Version: 2, Current: 10, Total: 2,
	}
}

// startInstance serves the data directory's socket with a controller that streams one playing
// state and skips to the next entry when asked, until the returned stop is called.
//
// Parameters:
//   - t: the test.
//   - data: the data directory.
//
// Returns:
//   - func(): stops the instance and waits for it.
func startInstance(t *testing.T, data string) func() {
	t.Helper()

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	ctrl := ipcmocks.NewMockController(t)
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(ctx context.Context) (<-chan playback.State, error) {
		states := make(chan playback.State, 1)
		states <- playback.State{Status: playback.StatusPlaying, Volume: 1}

		context.AfterFunc(ctx, func() { close(states) })

		return states, nil
	}).Maybe()
	ctrl.EXPECT().Next(mock.Anything).Return(nil).Maybe()

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var wg sync.WaitGroup

	srv := ipc.NewServer(&ipc.ServerOptions{
		Ctrl: ctrl, Items: ipcmocks.NewMockResolver(t), Settings: ipcmocks.NewMockConfigurer(t), Keeper: ipcmocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})

	t.Cleanup(stop)

	return stop
}

// TestNewCommands covers the commands that control the running gofi, under the names users
// type, and the queue's subcommands.
func TestNewCommands(t *testing.T) {
	t.Parallel()

	names := make([]string, 0)
	for _, cmd := range NewCommands(&root.Flags{}) {
		names = append(names, cmd.Name())

		if cmd.Name() == "queue" {
			for _, sub := range cmd.Commands() {
				names = append(names, "queue "+sub.Name())
			}
		}
	}

	assert.ElementsMatch(t, []string{
		"play", "pause", "resume", "toggle", "stop", "next", "prev", "seek", "volume", "repeat", "shuffle",
		"status", "queue", "queue add", "queue remove", "queue jump", "queue move", "queue clear",
		"queue reshuffle", "quit",
	}, names)
}
