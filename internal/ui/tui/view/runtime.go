// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Player is the playback controller as the views drive it.
type Player interface {
	// Jump plays the queue entry with id.
	Jump(ctx context.Context, id uint64) error
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
	// Move moves the queue entry with id by offset places in the play order.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every queue entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
}

// Runtime is what the TUI hands each view to reach outside itself.
type Runtime struct {
	// Player receives the playback commands of the view's keys and clicks.
	Player Player
	// Call turns a call into a command that runs outside the update loop and reports its failure.
	Call func(fn func(ctx context.Context) error) tea.Cmd
	// State returns the latest playback snapshot.
	State func() *playback.State
	// Gone reports how much of an item its source lets gofi play, or is nil when nothing is known
	// of any item.
	Gone func(key, ref string) media.Availability
}

// The playback controller is the views' player.
var _ Player = (*playback.Controller)(nil)
