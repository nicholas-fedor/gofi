// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/remote/mocks"
)

// expectOpened has the mock controller answer what each play asks to wait for its open: a
// subscription, and after a play the controller took, a state whose open has ended.
//
// Parameters:
//   - ctrl: the mock controller.
//   - plays: how many plays subscribe.
//   - taken: how many of them the controller takes.
func expectOpened(ctrl *mocks.MockController, plays, taken int) {
	ctrl.EXPECT().Subscribe(mock.Anything).RunAndReturn(func(context.Context) (<-chan playback.State, error) {
		return make(chan playback.State, 1), nil
	}).Times(plays)

	if taken > 0 {
		ctrl.EXPECT().State(mock.Anything).Return(playback.State{}, nil).Times(taken)
	}
}

// TestPlayWaitsForOpen covers play waiting for the entry to open.
//
// It answers once the state shows the entry playing. When nothing opened, it reports the failures
// with the entry's title, even when the open ended before the play's state was read. A state from
// before the play is not taken for the outcome.
func TestPlayWaitsForOpen(t *testing.T) {
	t.Parallel()

	failure := &queue.PlayError{Err: errRefused, Op: "open", Title: "Dead Air", ID: 4}
	queued := []queue.Entry{{Item: queue.Item{Source: "radio", Ref: "dead", Title: "Dead Air"}, ID: 4}}
	loading := playback.State{Queue: queued, Current: 4, Status: playback.StatusPlaying, Loading: true, Version: 5}
	playing := loading
	playing.Loading, playing.Version = false, 7
	failed := loading
	failed.Loading, failed.Status, failed.Err, failed.Version = false, playback.StatusStopped, failure, 7
	before := playback.State{Status: playback.StatusStopped, Version: 3}

	// tests lists the first state read after the play and the snapshots that follow it.
	tests := []struct {
		err   error
		name  string
		after playback.State
		later []playback.State
	}{
		{name: "opens", after: loading, later: []playback.State{before, playing}},
		{name: "fails", after: loading, later: []playback.State{before, failed}, err: failure},
		{name: "failed already", after: failed, err: failure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newRig(t)
			client, ctrl := r.remote, r.ctrl
			states := make(chan playback.State, 1)

			played := []queue.Item{queued[0].Item}

			r.folders.EXPECT().Expand(mock.Anything, []string{"/dead"}).Return([]string{"/dead"}, nil).Once()
			r.paths.EXPECT().FileTracks(mock.Anything, []string{"/dead"}).
				Return([]catalog.Track{queued[0].Item.Track}, nil).Once()
			ctrl.EXPECT().Subscribe(mock.Anything).Return(states, nil).Once()
			ctrl.EXPECT().Play(mock.Anything, played, 0).Return(nil).Once()
			// The snapshots after the play come once its state has been read.
			ctrl.EXPECT().State(mock.Anything).Run(func(context.Context) {
				go func() {
					for _, st := range tt.later {
						states <- st
					}
				}()
			}).Return(tt.after, nil).Once()

			err := client.Play(t.Context(), []string{"/dead"})
			if tt.err == nil {
				require.NoError(t, err)

				return
			}

			rpcErr, ok := errors.AsType[*ipc.Error](err)
			require.True(t, ok)
			assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
			assert.Equal(t, `play: open "Dead Air": refused`, rpcErr.Message)
		})
	}
}

// TestAwaitOpenEnds covers the other ends of the wait. Another command may play something else, and
// the wait ends on its state. The controller may stop, or the caller may give up.
func TestAwaitOpenEnds(t *testing.T) {
	t.Parallel()

	queued := []queue.Entry{{Item: queue.Item{Title: "Angel"}, ID: 4}}
	after := playback.State{Queue: queued, Current: 4, Status: playback.StatusPlaying, Loading: true, Version: 5}

	t.Run("something else plays", func(t *testing.T) {
		t.Parallel()

		states := make(chan playback.State, 1)
		states <- playback.State{Current: 9, Status: playback.StatusPlaying, Loading: true, Version: 6}

		st, err := awaitOpen(t.Context(), states, &after)
		require.NoError(t, err)
		assert.Equal(t, uint64(9), st.Current)
	})

	t.Run("the controller stops", func(t *testing.T) {
		t.Parallel()

		states := make(chan playback.State)
		close(states)

		_, err := awaitOpen(t.Context(), states, &after)
		require.ErrorIs(t, err, playback.ErrClosed)
	})

	t.Run("the caller gives up", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()

		_, err := awaitOpen(ctx, make(chan playback.State), &after)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

// TestClientPlayLinks covers links being read on the server, which plays what they name from the
// track the first one starts at. It also covers the refusals: no links, links that name nothing, a
// start past the end, and a resolver that fails.
func TestClientPlayLinks(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl
	ctx := t.Context()
	links := []string{"https://www.youtube.com/watch?v=Hw7-lights0&list=RDHw7-lights0"}
	read := []catalog.Track{{Source: "youtube:2", Ref: "nTR4o5Qy9dk"}, {Source: "youtube:2", Ref: "Hw7-lights0"}}
	resolved := []queue.Item{queue.ItemOf(read[0]), queue.ItemOf(read[1])}

	r.links.EXPECT().Links(mock.Anything, links).Return(read, 1, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, resolved, 1).Return(nil).Once()
	expectOpened(ctrl, 2, 2)

	require.NoError(t, client.PlayLinks(ctx, links))

	r.links.EXPECT().Links(mock.Anything, []string{"https://youtu.be/x"}).Return(read[:1], 7, nil).Once()
	ctrl.EXPECT().Play(mock.Anything, resolved[:1], 0).Return(nil).Once()

	require.NoError(t, client.PlayLinks(ctx, []string{"https://youtu.be/x"}), "a start past the end plays the first")

	rpcErr, ok := errors.AsType[*ipc.Error](client.PlayLinks(ctx, nil))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)

	r.links.EXPECT().Links(mock.Anything, []string{"https://youtu.be/empty"}).Return(nil, 0, nil).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.PlayLinks(ctx, []string{"https://youtu.be/empty"}))
	require.True(t, ok)
	assert.Equal(t, ipc.CodeInvalidParams, rpcErr.Code)

	r.links.EXPECT().Links(mock.Anything, links).Return(nil, 0, errRefused).Once()

	rpcErr, ok = errors.AsType[*ipc.Error](client.PlayLinks(ctx, links))
	require.True(t, ok)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")
	assert.Equal(t, "read links: refused", rpcErr.Message)
}
