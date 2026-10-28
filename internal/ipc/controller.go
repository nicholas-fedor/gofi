// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Controller is the part of the playback controller the favorite methods read: the queue whose
// current item they mark.
type Controller interface {
	// State returns the playback state.
	State(ctx context.Context) (playback.State, error)
}

// Player plays the items of a podcast episode as the playback methods play.
type Player interface {
	// Play replaces the queue with items, plays the one at start, and waits until the entry opens
	// or nothing does, returning the state the open ended in.
	Play(ctx context.Context, items []playback.Item, start int) (playback.State, error)
}
