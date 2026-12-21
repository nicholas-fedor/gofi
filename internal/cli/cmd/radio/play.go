// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback/remote"
)

// stationPlayer is the running gofi, which plays a station.
type stationPlayer interface {
	// PlayStation replaces the queue with the station called name and plays it.
	PlayStation(ctx context.Context, name string) error
}

// The running gofi plays stations.
var _ stationPlayer = remote.Remote{Client: nil}

// playStation replaces the running gofi's queue with a station and plays it.
//
// Parameters:
//   - ctx: bounds the call.
//   - player: the running gofi.
//   - name: the station name.
//
// Returns:
//   - error: the call failure, such as no station with that name, which the running gofi reports as
//     it is.
func playStation(ctx context.Context, player stationPlayer, name string) error {
	err := player.PlayStation(ctx, name)

	var rpcErr *ipc.Error

	if err == nil || errors.As(err, &rpcErr) {
		return err //nolint:wrapcheck // The running gofi's errors already say what failed.
	}

	return fmt.Errorf("play station: %w", err)
}
