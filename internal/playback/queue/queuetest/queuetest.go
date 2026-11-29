// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queuetest

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Empty reads a queue with no items and no current entry, for a test that reads no queue.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - queue.Saved: the empty queue.
//   - error: always nil.
func Empty(context.Context) (queue.Saved, error) {
	return queue.Saved{
		Items: nil, Order: nil, Current: -1, Position: 0, Volume: 0, Repeat: queue.RepeatOff, Shuffle: false,
	}, nil
}
