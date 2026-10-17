// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import "context"

// Warmer is a source whose items take a while to start, such as a YouTube video that yt-dlp
// resolves first, and that can do that part ahead of [Source.Open] for an item the listener is
// likely to play. A warm plays nothing and keeps nothing on disk. It also learns which items the
// source cannot play at all, which it reports from then on, so a list can show them and skip
// them without asking the source again.
//
//nolint:iface // Warmer is an optional plug-in contract. Its implementers and consumers live in other packages.
type Warmer interface {
	// Warm readies ref so a later open starts sooner. Warms of the same ref at the same time
	// share one run, and a source bounds how many run at once.
	//
	// Parameters:
	//   - ctx: bounds the warm, which ends early when it is canceled.
	//   - ref: the item.
	//
	// Returns:
	//   - error: why the warm failed, which changes nothing but the item's availability.
	Warm(ctx context.Context, ref string) error
	// Unavailable reports whether the source found that ref cannot play, such as a removed or
	// private video. It sends no request.
	//
	// Parameters:
	//   - ref: the item.
	//
	// Returns:
	//   - bool: whether the item is known to be unavailable.
	Unavailable(ref string) bool
}
