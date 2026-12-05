// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package catalog

import "time"

// PlayCount is how many times an item was played and when the last play was, as gofi's history or
// the item's server counts them.
type PlayCount struct {
	// Last is when the last play started, or the zero time when the item was never played or the
	// count does not say.
	Last time.Time
	// Count is how many plays counted.
	Count int
}
