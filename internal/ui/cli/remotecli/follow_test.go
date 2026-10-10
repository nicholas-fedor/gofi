// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	ipcmocks "github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// syncBuffer is a buffer that a follow writes to while the test reads it.
type syncBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards buf.
	mu sync.Mutex
}

// Write appends p.
//
// Parameters:
//   - p: the bytes to append.
//
// Returns:
//   - int: len(p).
//   - error: always nil.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns what was written.
//
// Returns:
//   - string: the contents.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// startInstance serves the data directory's socket with a controller that streams one playing
// state, until the returned stop is called.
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

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()

	var wg sync.WaitGroup

	srv := ipc.NewServer(ctrl, ipcmocks.NewMockResolver(t), ipcmocks.NewMockConfigurer(t), ipcmocks.NewMockKeeper(t), &log)

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})

	t.Cleanup(stop)

	return stop
}

// TestFollowAcrossRestarts covers a follow reporting gofi offline, picking up its state once it
// starts, reporting it offline again when it quits, and ending cleanly when canceled.
func TestFollowAcrossRestarts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		follow  func(ctx context.Context, data string, retry time.Duration, out *syncBuffer) error
		offline string
		playing string
	}{
		{
			name: "json",
			follow: func(ctx context.Context, data string, retry time.Duration, out *syncBuffer) error {
				return FollowJSON(ctx, data, retry, out)
			},
			offline: `"status":"offline"`,
			playing: `"status":"playing"`,
		},
		{
			name: "text",
			follow: func(ctx context.Context, data string, retry time.Duration, out *syncBuffer) error {
				return FollowText(ctx, data, retry, out)
			},
			offline: "gofi is not running",
			playing: "playing  nothing queued",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())

			var (
				out       syncBuffer
				wg        sync.WaitGroup
				followErr error
			)

			wg.Go(func() { followErr = tt.follow(ctx, data, 5*time.Millisecond, &out) })

			waitFor := func(text string, count int) {
				require.Eventually(t, func() bool { return strings.Count(out.String(), text) >= count },
					5*time.Second, 5*time.Millisecond, "waiting for %q", text)
			}

			waitFor(tt.offline, 1)

			stop := startInstance(t, data)
			waitFor(tt.playing, 1)

			stop()
			waitFor(tt.offline, 2)

			cancel()
			wg.Wait()

			require.NoError(t, followErr)
			assert.Equal(t, 2, strings.Count(out.String(), tt.offline), "offline is reported once per outage")
		})
	}
}

// TestFollowWriteFailure covers a follow ending when its output fails.
func TestFollowWriteFailure(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	require.ErrorIs(t, FollowText(t.Context(), data, time.Millisecond, failWriter{}), errWrite)

	startInstance(t, data)
	require.ErrorIs(t, FollowJSON(t.Context(), data, time.Millisecond, failWriter{}), errWrite)
}
