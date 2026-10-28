// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/ipctest"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
	remotemocks "github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// TestPlayNotRunning covers playing without a running gofi, which plays nothing.
func TestPlayNotRunning(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	require.ErrorIs(t, playEpisode(t.Context(), &out, t.TempDir(), "Alpha", ""), ipc.ErrNotRunning)
}

// TestPlayRunning covers playing an episode in the running gofi: an episode never started plays
// from its start, and a name nothing matches is refused.
func TestPlayRunning(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	ctrl := remotemocks.NewMockController(t)
	ipctest.ServePodcasts(t, data, ipcmocks.NewMockKeeper(t), ctrl, httpx.NewClient())

	var out bytes.Buffer

	require.NoError(t, addURL(t, &out, data, newFeed(t, "Alpha", &atomic.Bool{})))

	// The play waits on the snapshots until its episode opens, which the state shows done.
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Once()
	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(nil).Once()

	out.Reset()
	require.NoError(t, playEpisode(t.Context(), &out, data, "Alpha", "1"))
	assert.Equal(t, "Playing One from Alpha.\n", out.String())

	require.ErrorContains(t, playEpisode(t.Context(), &out, data, "Beta", ""), "no podcast matches")
}
