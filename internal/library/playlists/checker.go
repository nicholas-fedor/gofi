// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Checker tells which playlist entries can still play, as [availability.Checker] does.
type Checker interface {
	// Check returns whether each item can still play, in the order of items.
	//
	// Parameters:
	//   - ctx: bounds the check.
	//   - items: the entries' items.
	//
	// Returns:
	//   - []availability.Availability: one per item.
	//   - error: the check failure.
	Check(ctx context.Context, items []queue.Item) ([]availability.Availability, error)
}

// The library's own check reads what the database records and the local files.
var _ Checker = (*availability.Checker)(nil)
