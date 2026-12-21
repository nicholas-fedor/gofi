// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// Player plays the items of a detail.
type Player[T any] interface {
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
	// Play replaces the queue with items and plays from the one at start.
	Play(ctx context.Context, items []T, start int) error
}

// RowZone is a track row of a detail. A click selects it, a double-click plays from it, and the
// wheel scrolls the tracks.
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

// barID names the scrollbar of a detail's tracks in its [scrollbar.Zone].
type barID struct{}

// Play returns the command of a Play or a Shuffle button, which plays items from the first, once
// shuffle is on for the Shuffle button.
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

	start := Start(zone, ctrl)

	return call(func(ctx context.Context) error { return start(ctx, items) })
}

// Start returns what a Play or a Shuffle button does, to run in the calling goroutine.
//
// It plays the items from the first, once shuffle is on for the Shuffle button.
//
// Parameters:
//   - zone: the button.
//   - ctrl: the controller.
//
// Returns:
//   - func([context.Context], []T) error: plays the items under the context, and returns the failed
//     controller call.
func Start[T any](zone PlayZone, ctrl Player[T]) func(ctx context.Context, items []T) error {
	return func(ctx context.Context, items []T) error {
		if zone.Shuffle {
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
	}
}
