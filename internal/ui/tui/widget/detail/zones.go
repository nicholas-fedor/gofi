// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// Player plays the items of a detail, as the playback controller plays queue items.
type Player[T any] interface {
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
	// Play replaces the queue with items and plays from the one at start.
	Play(ctx context.Context, items []T, start int) error
}

// RowZone is a track row of a detail. A click selects it, a double-click plays from it, and the
// wheel moves the cursor.
type RowZone struct {
	// Index is the track's place in the list.
	Index int
}

// PlayZone is the Play or the Shuffle button of a detail.
type PlayZone struct {
	// Shuffle reports whether the button turns shuffle on before it plays.
	Shuffle bool
}

// AddZone is the Add to queue button of a detail.
type AddZone struct{}

// BackZone is the back hint of a detail, which goes back to the list it opened from.
type BackZone struct{}

// BackMsg asks the caller to close the detail and show the list it opened from again.
type BackMsg struct{}

// Play returns the command of a Play or a Shuffle button: it plays items from the first, and the
// Shuffle button turns shuffle on first.
//
// Parameters:
//   - zone: the button.
//   - call: runs the controller calls outside the update loop and reports their failure.
//   - ctrl: the controller.
//   - items: the items to play.
//
// Returns:
//   - tea.Cmd: the play command, or nil when there is nothing to play.
func Play[T any](
	zone PlayZone, call func(fn func(ctx context.Context) error) tea.Cmd, ctrl Player[T], items []T,
) tea.Cmd {
	if len(items) == 0 {
		return nil
	}

	shuffle := zone.Shuffle

	return call(func(ctx context.Context) error {
		if shuffle {
			err := ctrl.SetShuffle(ctx, true)
			if err != nil {
				return fmt.Errorf("shuffle: %w", err)
			}
		}

		err := ctrl.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// Back is the command that asks the caller to close a detail, as esc and the back hint do.
//
// Returns:
//   - tea.Msg: a BackMsg.
//
//nolint:ireturn // A command delivers its message as a [tea.Msg].
func Back() tea.Msg {
	return BackMsg{}
}
