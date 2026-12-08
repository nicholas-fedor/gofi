// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
)

// TestSeekAnsweredOnce covers each way a seek waiting for its track to reopen ends. It gets
// exactly one answer:
//   - nil when a later seek replaces it.
//   - [engine.ErrNotCurrent] when a track change abandons it.
//   - [ErrClosed] when the controller stops.
//
// The answers are counted once the controller has stopped, so every goroutine it started has
// ended.
func TestSeekAnsweredOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// end ends the seeks, given the answers of the first seek, and returns the answers of
		// every seek it made.
		end func(t *testing.T, h *harness, remote *remoteOpener, first chan error) []chan error
		// name names the case.
		name string
	}{
		{
			name: "replaced",
			end: func(t *testing.T, h *harness, remote *remoteOpener, first chan error) []chan error {
				t.Helper()

				second := seekCounted(t, h, 3*time.Second)
				<-remote.started
				require.NoError(t, answer(t, first))

				remote.gate <- struct{}{}
				require.NoError(t, answer(t, second))

				return []chan error{first, second}
			},
		},
		{
			name: "abandoned",
			end: func(t *testing.T, h *harness, _ *remoteOpener, first chan error) []chan error {
				t.Helper()

				require.NoError(t, h.c.Next(t.Context()))
				require.ErrorIs(t, answer(t, first), engine.ErrNotCurrent)

				return []chan error{first}
			},
		},
		{
			name: "shutdown",
			end: func(t *testing.T, h *harness, _ *remoteOpener, first chan error) []chan error {
				t.Helper()

				h.stop()
				require.ErrorIs(t, answer(t, first), ErrClosed)

				return []chan error{first}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newRemote(map[string]int{"a": 5000, "b": 1000})
			remote.gate = make(chan struct{})
			h := startRemote(t, remote)

			first := seekCounted(t, h, time.Second)
			<-remote.started

			replies := tt.end(t, h, remote, first)

			h.stop()

			for _, reply := range replies {
				assert.Empty(t, reply, "a seek gets no second answer")
			}
		})
	}
}

// seekCounted starts a seek on the controller goroutine with a reply channel that has room for
// two answers, so a second answer to the one seek would show. An answer the seek gives at once
// goes on the channel too, as the command loop sends it.
//
// Parameters:
//   - t: the test.
//   - h: the harness.
//   - pos: the position to seek to.
//
// Returns:
//   - chan error: the answers of the seek.
func seekCounted(t *testing.T, h *harness, pos time.Duration) chan error {
	t.Helper()

	reply := make(chan error, 2)

	require.NoError(t, h.c.do(t.Context(), func(ctx context.Context) error {
		err := h.c.countedSeek(ctx, pos, reply)
		if !errors.Is(err, errDeferred) {
			reply <- err
		}

		return nil
	}))

	return reply
}

// answer returns the first answer of a seek, and fails the test when none comes within 5 seconds.
//
// Parameters:
//   - t: the test.
//   - reply: the answers of the seek.
//
// Returns:
//   - error: the answer.
func answer(t *testing.T, reply <-chan error) error {
	t.Helper()

	select {
	case err := <-reply:
		return err
	case <-time.After(eventually):
		require.FailNow(t, "the seek was never answered")

		return nil
	}
}
