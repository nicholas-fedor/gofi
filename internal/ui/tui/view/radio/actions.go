// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// action is what a key does with the station under the cursor, such as play.
type action func(ctx context.Context, ctrl view.Player, item *playback.Item) error

// play replaces the queue with a station and plays it, as gofi radio play does.
//
// Parameters:
//   - ctx: bounds the call.
//   - ctrl: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func play(ctx context.Context, ctrl view.Player, item *playback.Item) error {
	err := ctrl.Play(ctx, []playback.Item{*item}, 0)
	if err != nil {
		return fmt.Errorf("play station: %w", err)
	}

	return nil
}

// enqueue appends a station to the queue.
//
// Parameters:
//   - ctx: bounds the call.
//   - ctrl: the controller.
//   - item: the station.
//
// Returns:
//   - error: the controller failure.
func enqueue(ctx context.Context, ctrl view.Player, item *playback.Item) error {
	err := ctrl.Add(ctx, []playback.Item{*item})
	if err != nil {
		return fmt.Errorf("add station: %w", err)
	}

	return nil
}

// itemOf returns the queue item that plays a station from its stream URL, as the remote
// control's radio.play builds it.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - playback.Item: the item, titled with the station's name, with the codec and bitrate known
//     of its stream.
func itemOf(station *Station) playback.Item {
	return stations.Item(station.Name, station.URL, station.Codec, station.Kbps)
}
