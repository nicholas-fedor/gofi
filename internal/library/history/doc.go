// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package history keeps what the user heard in gofi's database.
//
// It keeps one play for each time a queue entry was heard long enough to count, as [Follow] decides
// from the controller's snapshots.
//
// Each play keeps a snapshot of what gofi showed of it. A play keeps no address or credential: a
// station's play keeps the station's ID and name and the title its stream named, but never its
// stream's address.
//
// The newest 10000 plays are kept, and older ones go as new ones arrive. Each item also keeps a
// play count, which every play it keeps adds to. The count still includes the plays that have gone.
package history
