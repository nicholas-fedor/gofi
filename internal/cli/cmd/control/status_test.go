// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/control/mocks"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// syncBuffer is a buffer that a follow writes to while the test reads it.
type syncBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards the buffer.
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

// TestShowStatus covers status and status as JSON writing the state, and a failed status call
// naming what failed.
func TestShowStatus(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	player := mocks.NewMockPlayer(t)
	player.EXPECT().Status(mock.Anything).Return(designStatus(), nil).Twice()
	player.EXPECT().Status(mock.Anything).Return(remote.Status{}, errWrite).Twice()

	var out bytes.Buffer

	require.NoError(t, showStatus(ctx, player, &out))
	require.NoError(t, showStatusJSON(ctx, player, &out))
	assert.Contains(t, out.String(), "paused  untitled")
	assert.Contains(t, out.String(), `"current":10`)

	require.EqualError(t, showStatus(ctx, player, &out), "status: write refused")
	require.EqualError(t, showStatusJSON(ctx, player, &out), "status: write refused")
}

// TestWriteStatus covers these cases:
//   - the two status lines.
//   - an hour-long track.
//   - a playback error.
//   - an empty queue.
//   - an entry that is opening.
//   - a muted output, whose volume is the level it returns to.
//   - a set sleep timer, with the time it has left.
func TestWriteStatus(t *testing.T) {
	t.Parallel()

	st := designStatus()

	var out bytes.Buffer
	require.NoError(t, writeStatus(&out, &st, time.Now()))
	assert.Equal(t, "paused  untitled\n1:01 / 1:02:05 · volume 70% · repeat all · shuffle on\n", out.String())

	st = remote.Status{Status: "stopped", Repeat: "off", Error: "decode failed", Volume: 1}
	out.Reset()
	require.NoError(t, writeStatus(&out, &st, time.Now()))
	assert.Equal(t, "stopped  nothing queued\n0:00 / 0:00 · volume 100% · repeat off · shuffle off\n"+
		"error  decode failed\n", out.String())

	require.ErrorIs(t, writeStatus(failWriter{}, &st, time.Now()), errWrite)

	muted := designStatus()
	muted.Muted = true
	out.Reset()
	require.NoError(t, writeStatus(&out, &muted, time.Now()))
	assert.Contains(t, out.String(), " · volume 70% muted · ")

	radio := designStatus()
	radio.StreamTitle = "Air - La femme d'argent"

	out.Reset()
	require.NoError(t, writeStatus(&out, &radio, time.Now()))
	assert.True(t, strings.HasPrefix(out.String(), "paused  Air - La femme d'argent · untitled\n"))

	loading := designStatus()
	loading.Status, loading.Loading = "playing", true

	out.Reset()
	require.NoError(t, writeStatus(&out, &loading, time.Now()))
	assert.True(t, strings.HasPrefix(out.String(), "loading  untitled\n"), "an entry that opens reads loading")

	now := time.UnixMilli(1_800_000_000_000)
	slept := designStatus()
	slept.Sleep = &remote.Sleep{AtMs: now.Add(24 * time.Minute).UnixMilli(), TrackEnd: false}

	out.Reset()
	require.NoError(t, writeStatus(&out, &slept, now))
	assert.Contains(t, out.String(), " · shuffle on · sleep in 24 min\n", "a set sleep timer ends the line")
}

// TestWriteStatusJSON covers the state written as one JSON line.
func TestWriteStatusJSON(t *testing.T) {
	t.Parallel()

	st := remote.Status{Status: "stopped", Repeat: "off"}

	var out bytes.Buffer
	require.NoError(t, writeStatusJSON(&out, &st))
	assert.JSONEq(t, `{"status":"stopped","repeat":"off","version":0,"queueVersion":0,"current":0,
		"positionMs":0,"durationMs":0,"queueLength":0,"volume":0,"shuffle":false}`, out.String())

	require.ErrorIs(t, writeStatusJSON(failWriter{}, &st), errWrite)
}

// TestFollowAcrossRestarts covers a follow that:
//   - reports gofi offline.
//   - picks up gofi's state once gofi starts.
//   - reports gofi offline again when it quits.
//   - ends cleanly when canceled.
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
				return followJSON(ctx, data, retry, out)
			},
			offline: `"status":"offline"`,
			playing: `"status":"playing"`,
		},
		{
			name: "text",
			follow: func(ctx context.Context, data string, retry time.Duration, out *syncBuffer) error {
				return followText(ctx, data, retry, out)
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

// TestFollowFull covers a text follow of a gofi with too many connections. It says so, not that gofi
// is not running, and picks up the state once the others disconnect.
func TestFollowFull(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	startInstance(t, data)

	var held []*ipc.Client

	for {
		client, err := session.Dial(t.Context(), data)
		if err != nil {
			require.ErrorIs(t, err, ipc.ErrFull)

			break
		}

		held = append(held, client)
	}

	ctx, cancel := context.WithCancel(t.Context())

	var (
		out       syncBuffer
		wg        sync.WaitGroup
		followErr error
	)

	wg.Go(func() { followErr = followText(ctx, data, 5*time.Millisecond, &out) })

	require.Eventually(t, func() bool { return out.String() != "" }, 5*time.Second, 5*time.Millisecond)
	assert.Equal(t, "gofi has too many connections\n", out.String())

	for _, client := range held {
		require.NoError(t, client.Close())
	}

	require.Eventually(t, func() bool { return strings.Contains(out.String(), "playing") },
		5*time.Second, 5*time.Millisecond, "the state once there is room")

	cancel()
	wg.Wait()
	require.NoError(t, followErr)
}

// TestFollowWriteFailure covers a follow ending when its output fails.
func TestFollowWriteFailure(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	require.ErrorIs(t, followText(t.Context(), data, time.Millisecond, failWriter{}), errWrite)

	startInstance(t, data)
	require.ErrorIs(t, followJSON(t.Context(), data, time.Millisecond, failWriter{}), errWrite)
}
