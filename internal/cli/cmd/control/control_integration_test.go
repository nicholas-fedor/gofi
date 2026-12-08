// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	sourcecmd "github.com/nicholas-fedor/gofi/internal/cli/cmd/source"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// gofi runs the root command with arguments against the data directory and returns its output.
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

	root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
	root.SetArgs(append([]string{"--data-dir", data}, args...))
	root.SetOut(&out)
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())

	return out.String(), err
}

// resolvers are the mocks that turn what the commands name into queue items.
type resolvers struct {
	// folders turns files and folders into files.
	folders *remotemocks.MockFolderExpander
	// paths turns file paths into items.
	paths *remotemocks.MockPathResolver
	// links reads what links name.
	links *remotemocks.MockLinkResolver
}

// serve runs an IPC server for the data directory with a mock controller until the test ends.
//
// Parameters:
//   - t: the test.
//   - data: the data directory whose socket the server binds.
//
// Returns:
//   - *remotemocks.MockController: the controller mock.
//   - *resolvers: the mocks that turn paths and links into queue items.
func serve(t *testing.T, data string) (*remotemocks.MockController, *resolvers) {
	t.Helper()

	resolved, err := dirs.Resolve(data)
	require.NoError(t, err)
	require.NoError(t, resolved.Ensure())

	ln, err := ipc.Listen(t.Context(), resolved.Socket())
	require.NoError(t, err)

	ctrl := remotemocks.NewMockController(t)
	items := &resolvers{
		folders: remotemocks.NewMockFolderExpander(t), paths: remotemocks.NewMockPathResolver(t),
		links: remotemocks.NewMockLinkResolver(t),
	}
	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var wg sync.WaitGroup

	playing := remote.Deps{
		Ctrl: ctrl, Folders: items.folders, Paths: items.paths, Stations: remotemocks.NewMockStationResolver(t),
		Links: items.links,
	}
	srv := ipc.NewServer(&ipc.ServerOptions{
		Log: &log,
	})
	remote.Serve(srv, playing)

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
	})

	return ctrl, items
}

// TestNotRunning covers a command failing with ipc.ErrNotRunning when no gofi runs on the data
// directory.
func TestNotRunning(t *testing.T) {
	t.Parallel()

	_, err := gofi(t, t.TempDir(), "pause")
	require.ErrorIs(t, err, ipc.ErrNotRunning)
}

// TestCommands covers the running instance receiving each command with its arguments, and
// status and queue printing the state.
func TestCommands(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctrl, items := serve(t, data)

	track := filepath.Join(t.TempDir(), "a.flac")
	require.NoError(t, os.WriteFile(track, nil, 0o600))

	item := queue.Item{
		Source: "local", Ref: track, Title: "Angel", Artist: "Massive Attack",
		Album: "Mezzanine", Year: 1998, Duration: 379 * time.Second,
	}
	st := playback.State{
		Err: nil, Queue: []queue.Entry{{Item: item, ID: 1}}, Version: 3, Current: 1,
		Position: 30 * time.Second, Duration: item.Duration, Volume: 0.5,
		Status: playback.StatusPlaying, Repeat: queue.RepeatOff, Shuffle: false,
	}

	ctrl.EXPECT().State(mock.Anything).Return(st, nil)
	// Each play waits on the snapshots until its entry opens, which st shows done.
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Twice()
	items.folders.EXPECT().Expand(mock.Anything, []string{track}).Return([]string{track}, nil).Twice()
	items.paths.EXPECT().FileTracks(mock.Anything, []string{track}).Return([]catalog.Track{item.Track}, nil).Twice()
	ctrl.EXPECT().Play(mock.Anything, []queue.Item{item}, 0).Return(nil).Once()
	ctrl.EXPECT().Add(mock.Anything, []queue.Item{item}).Return(nil).Once()

	video := catalog.Track{Source: "youtube:2", Ref: "dQw4w9WgXcQ", Title: "Night Drive"}
	items.links.EXPECT().Links(mock.Anything, []string{"https://youtu.be/dQw4w9WgXcQ"}).
		Return([]catalog.Track{video}, 0, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, []queue.Item{queue.ItemOf(video)}, 0).Return(nil).Once()

	for _, name := range []string{"Pause", "Resume", "Toggle", "Stop", "Next", "Prev"} {
		ctrl.On(name, mock.Anything).Return(nil).Once()
	}

	ctrl.EXPECT().Seek(mock.Anything, 20*time.Second).Return(nil).Once()
	ctrl.EXPECT().SetVolume(mock.Anything, mock.Anything).Return(nil).Once()
	ctrl.EXPECT().SetRepeat(mock.Anything, queue.RepeatAll).Return(nil).Once()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()
	ctrl.EXPECT().Jump(mock.Anything, uint64(1)).Return(nil).Once()
	ctrl.EXPECT().Remove(mock.Anything, uint64(1)).Return(nil).Once()
	ctrl.EXPECT().Move(mock.Anything, uint64(1), -2).Return(nil).Once()
	ctrl.EXPECT().Move(mock.Anything, uint64(1), 3).Return(nil).Once()
	ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once()

	for _, args := range [][]string{
		{"play", track},
		{"play", "https://youtu.be/dQw4w9WgXcQ"},
		{"queue", "add", track},
		{"pause"},
		{"resume"},
		{"toggle"},
		{"stop"},
		{"next"},
		{"prev"},
		{"seek", "--", "-10s"},
		{"volume", "+5"},
		{"repeat", "all"},
		{"shuffle"},
		{"queue", "jump", "1"},
		{"queue", "remove", "1"},
		{"queue", "move", "1", "--", "-2"},
		{"queue", "move", "1", "3"},
		{"queue", "clear"},
		{"queue", "reshuffle"},
	} {
		_, err := gofi(t, data, args...)
		require.NoError(t, err, "gofi %v", args)
	}

	out, err := gofi(t, data, "status")
	require.NoError(t, err)
	assert.Equal(t, "playing  Angel · Massive Attack · Mezzanine\n0:30 / 6:19 · volume 50% · repeat off · shuffle off\n", out)

	out, err = gofi(t, data, "status", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"status":"playing"`)

	out, err = gofi(t, data, "queue")
	require.NoError(t, err)
	assert.Equal(t, "▶ 1  Angel · Massive Attack · Mezzanine  6:19\n", out)
}

// TestQuitOwnTUI covers gofi quit against a gofi that runs its own TUI. That gofi refuses it,
// since its TUI quits it.
func TestQuitOwnTUI(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	serve(t, data)

	_, err := gofi(t, data, "quit")
	require.ErrorContains(t, err, "gofi runs its own TUI, so quit it there")
}

// TestStatusFollowStops covers status --follow, in text and JSON, ending without an error when
// it is canceled.
func TestStatusFollowStops(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"status", "--follow"}, {"status", "-f", "--json"}} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		root := cmd.NewRootCmd(sourcecmd.Deps{}, nil, nil, nil)
		root.SetArgs(append([]string{"--data-dir", t.TempDir()}, args...))
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)

		require.NoError(t, root.ExecuteContext(ctx), "gofi %v", args)
	}
}
