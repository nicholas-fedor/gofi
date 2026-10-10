// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// radioPlay replaces the queue with a station and plays it, as gofi radio play does.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func radioPlay(ctx context.Context, player queuer, item playback.Item) error {
	err := player.Play(ctx, []playback.Item{item}, 0)
	if err != nil {
		return fmt.Errorf("play station: %w", err)
	}

	return nil
}

// radioQueue appends a station to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func radioQueue(ctx context.Context, player queuer, item playback.Item) error {
	err := player.Add(ctx, []playback.Item{item})
	if err != nil {
		return fmt.Errorf("add station: %w", err)
	}

	return nil
}
