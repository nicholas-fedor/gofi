// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// unknown stands for a date the feed does not give.
const unknown = "-"

// errSomeFailed is returned when some of the feeds a command fetched failed, after the command
// reported each.
var errSomeFailed = errors.New("some feeds failed")

// episodeCount counts episodes in words.
//
// Parameters:
//   - n: how many.
//
// Returns:
//   - string: such as 1 episode or 200 episodes.
func episodeCount(n int) string {
	return format.Count(n, "episode", "episodes")
}
