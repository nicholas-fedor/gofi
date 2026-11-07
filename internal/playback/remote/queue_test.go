// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// queuedState returns a state with n local tracks queued at queue version version, and the
// first one current.
//
// Parameters:
//   - n: how many tracks to queue.
//   - version: the queue version.
//
// Returns:
//   - playback.State: the state.
func queuedState(n int, version uint64) playback.State {
	queued := make([]queue.Entry, 0, n)
	for i := range n {
		queued = append(queued, queue.Entry{
			Item: queue.Item{Source: "local", Ref: fmt.Sprintf("/m/%d.flac", i), Title: strconv.Itoa(i)},
			ID:   uint64(i + 1),
		})
	}

	return playback.State{Queue: queued, QueueVersion: version, Current: 1, Status: playback.StatusPlaying}
}

// TestClientQueue covers reading a queue longer than a page, page by page. A queue that changes
// between pages is read again from the start. It also covers an empty queue.
func TestClientQueue(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl

	long := queuedState(maxQueuePage+1, 1)
	changed := queuedState(maxQueuePage+2, 2)

	// The first read sees version 1 and then version 2, so it starts over and reads version 2.
	ctrl.EXPECT().State(mock.Anything).Return(long, nil).Once()
	ctrl.EXPECT().State(mock.Anything).Return(changed, nil).Times(3)

	got, err := client.Queue(t.Context())
	require.NoError(t, err)
	assert.Equal(t, QueuePage{Entries: queueOf(changed.Queue), Version: 2, Current: 1, Total: maxQueuePage + 2}, got)

	ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Once()

	empty, err := client.Queue(t.Context())
	require.NoError(t, err)
	assert.Empty(t, empty.Entries)
}

// TestClientQueueChanging covers a queue that changes between every two pages, which the client
// gives up reading.
func TestClientQueueChanging(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl

	version := uint64(0)
	ctrl.EXPECT().State(mock.Anything).RunAndReturn(func(context.Context) (playback.State, error) {
		version++

		return queuedState(maxQueuePage+1, version), nil
	})

	_, err := client.Queue(t.Context())
	require.ErrorIs(t, err, ErrQueueChanging)
}

// TestQueueListParams covers the pages the server refuses: a negative offset and a limit out of
// range, and a page past the end, which is empty.
func TestQueueListParams(t *testing.T) {
	t.Parallel()

	ctrl := mocks.NewMockController(t)
	ctrl.EXPECT().State(mock.Anything).Return(queuedState(3, 1), nil).Maybe()

	deps := Deps{Ctrl: ctrl, Paths: nil, Stations: nil, Links: nil}

	for _, params := range []pageParams{{Offset: -1, Limit: 1}, {Offset: 0, Limit: 0}, {Offset: 0, Limit: 1001}} {
		_, err := deps.queueList(t.Context(), params)
		rpcErr, ok := errors.AsType[*ipc.Error](err)
		require.True(t, ok, "%+v", params)
		assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code, "%+v", params)
	}

	page, err := deps.queueList(t.Context(), pageParams{Offset: 5, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, QueuePage{Entries: []Entry{}, Version: 1, Current: 1, Total: 3}, page)

	page, err = deps.queueList(t.Context(), pageParams{Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, QueuePage{Entries: queueOf(queuedState(3, 1).Queue[1:2]), Version: 1, Current: 1, Total: 3}, page)
}
