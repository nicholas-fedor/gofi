// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestClientEditsTheQueue covers that the controller receives the queue edits with their arguments,
// and that an unknown entry is returned as a server error that says what failed.
func TestClientEditsTheQueue(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	client, ctrl := r.remote, r.ctrl
	ctx := t.Context()

	ctrl.EXPECT().Move(mock.Anything, uint64(7), -2).Return(nil).Once()
	ctrl.EXPECT().Move(mock.Anything, uint64(9), 1).Return(playback.ErrNotFound).Once()
	ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once()

	require.NoError(t, client.Move(ctx, 7, -2))

	var rpcErr *ipc.Error

	require.ErrorAs(t, client.Move(ctx, 9, 1), &rpcErr)
	assert.Equal(t, "move in queue: queue entry not found", rpcErr.Message)
	assert.NotEqual(t, ipc.CodeInvalidParams, rpcErr.Code, "the failure is no refusal")

	require.NoError(t, client.Clear(ctx))
	require.NoError(t, client.Reshuffle(ctx))
}
