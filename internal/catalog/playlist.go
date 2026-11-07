// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "time"

// Playlist is a playlist a source lists, such as a YouTube playlist or mix.
type Playlist struct {
	// Source is the key of the source that lists the playlist, such as "youtube:4".
	Source string
	// Ref identifies the playlist within its source, for listing its tracks and fetching its
	// cover. It is opaque and never carries credentials.
	Ref string
	// Title is the playlist name.
	Title string
	// Owner is who made the playlist, such as a channel, or "" when unknown.
	Owner string
	// Count is how many tracks the playlist holds, or 0 when unknown.
	Count int
	// Duration is the total length of the playlist's tracks, or 0 when unknown.
	Duration time.Duration
}
