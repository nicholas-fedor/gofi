// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// TestPlayNotRunning covers playing without a running gofi, which plays nothing.
func TestPlayNotRunning(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	require.ErrorIs(t, playPlaylist(t.Context(), &out, t.TempDir(), "Mix", false), ipc.ErrNotRunning)
	require.ErrorIs(t, playPlaylist(t.Context(), &out, t.TempDir(), "Mix", true), ipc.ErrNotRunning)
}

// TestPlayRunning covers playing a playlist in the running gofi. The entries that can play replace
// the queue, in order or shuffled, and the report counts the ones left out. A playlist with nothing
// that can play is refused without playing.
func TestPlayRunning(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	file := filepath.Join(t.TempDir(), "here.flac")
	require.NoError(t, os.WriteFile(file, []byte("fLaC"), 0o600))

	moved := queue.Item{Source: "local", Ref: "/nowhere/gone.flac", Title: "Gone"}
	here := queue.Item{Source: "local", Ref: file, Title: "Here"}
	saveQueue(t, data, 0, moved, here)
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))
	require.NoError(t, createPlaylist(ctx, &out, data, "Empty"))

	ctrl := remotemocks.NewMockController(t)
	ipctest.ServePlaylists(t, data, ctrl)

	// Each play waits on the snapshots until its entry opens, which the state shows done.
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Twice()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Twice()
	queued := here
	queued.From = playlists.Origin(1)
	ctrl.EXPECT().Play(mock.Anything, []queue.Item{queued}, 0).Return(nil).Twice()
	ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once()

	out.Reset()
	require.NoError(t, playPlaylist(ctx, &out, data, "mix", false))
	require.NoError(t, playPlaylist(ctx, &out, data, "mix", true))
	assert.Equal(t, "Playing Mix, 1 track, leaving out 1 unavailable.\n"+
		"Playing Mix, 1 track, leaving out 1 unavailable.\n", out.String())

	require.ErrorContains(t, playPlaylist(ctx, &out, data, "Empty", false), "nothing in the playlist can play")
	require.ErrorContains(t, playPlaylist(ctx, &out, data, "Other", false), "no playlist with that name")
}
