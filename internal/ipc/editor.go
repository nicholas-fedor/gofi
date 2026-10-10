// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
)

// Editor rearranges the queue in place and leaves the current entry as it is. The playback
// controller implements it for the server, and [Client] implements it for commands.
type Editor interface {
	// Move moves an entry by offset places in play order, up when offset is negative.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
}

var _ Editor = (*Client)(nil)

// Clear removes every queue entry except the current one.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Clear(ctx context.Context) error {
	return c.call(ctx, methodQueueClear, nil, nil)
}

// Move moves a queue entry by offset places in play order, up when offset is negative.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry ID.
//   - offset: how many places to move the entry.
//
// Returns:
//   - error: the call failure.
func (c *Client) Move(ctx context.Context, id uint64, offset int) error {
	return c.call(ctx, methodQueueMove, moveParams{ID: id, Offset: offset}, nil)
}

// Reshuffle shuffles the queue entries up next once, keeping the shuffle mode.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the call failure.
func (c *Client) Reshuffle(ctx context.Context) error {
	return c.call(ctx, methodQueueReshuffle, nil, nil)
}
