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
	"github.com/stretchr/testify/require"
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

// TestFollowWriteFailure covers a follow ending when its output fails.
func TestFollowWriteFailure(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	require.ErrorIs(t, followText(t.Context(), data, time.Millisecond, failWriter{}), errWrite)

	startInstance(t, data)
	require.ErrorIs(t, followJSON(t.Context(), data, time.Millisecond, failWriter{}), errWrite)
}
