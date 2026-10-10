// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestClientEditsTheQueue covers the queue edits reaching the controller with their arguments,
// and an unknown entry coming back as a server error that says what failed.
func TestClientEditsTheQueue(t *testing.T) {
	t.Parallel()

	client, ctrl, _ := newPipeClient(t)
	ctx := t.Context()

	ctrl.EXPECT().Move(mock.Anything, uint64(7), -2).Return(nil).Once()
	ctrl.EXPECT().Move(mock.Anything, uint64(9), 1).Return(playback.ErrNotFound).Once()
	ctrl.EXPECT().Clear(mock.Anything).Return(nil).Once()
	ctrl.EXPECT().Reshuffle(mock.Anything).Return(nil).Once()

	require.NoError(t, client.Move(ctx, 7, -2))

	var rpcErr *Error

	require.ErrorAs(t, client.Move(ctx, 9, 1), &rpcErr)
	assert.Equal(t, &Error{Message: "move in queue: queue entry not found", Code: CodeFailed}, rpcErr)

	require.NoError(t, client.Clear(ctx))
	require.NoError(t, client.Reshuffle(ctx))
}

// TestMoveRejectsBadParams covers a move whose offset is not a number getting an invalid params
// error without reaching the controller.
func TestMoveRejectsBadParams(t *testing.T) {
	t.Parallel()

	conn := serveOnPipe(t, mocks.NewMockController(t), mocks.NewMockResolver(t))

	got := exchange(t, conn,
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"proto":1}}`,
		`{"jsonrpc":"2.0","id":2,"method":"queue.move","params":{"id":3,"offset":"up"}}`,
	)

	assert.Equal(t, []string{
		`{"jsonrpc":"2.0","result":{"proto":1},"id":1}`,
		`{"error":{"message":"invalid params","code":-32602},"jsonrpc":"2.0","id":2}`,
	}, got)
}
