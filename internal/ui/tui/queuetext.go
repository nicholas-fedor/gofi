// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// queueCount describes the queue for the panel title, such as "18 tracks · 1 h 38 min".
//
// Parameters:
//   - entries: the queue.
//
// Returns:
//   - string: the track count and total time, or "" when the queue is empty.
func queueCount(entries []playback.Entry) string {
	if len(entries) == 0 {
		return ""
	}

	var total time.Duration

	for _, e := range entries {
		total += e.Item.Duration
	}

	noun := " tracks"
	if len(entries) == 1 {
		noun = " track"
	}

	return thousands(len(entries)) + noun + separator + queueTotal(total)
}

// queueTotal formats a total time to the nearest minute, such as "1 h 38 min" or "38 min".
//
// Parameters:
//   - total: the total time.
//
// Returns:
//   - string: the formatted time.
func queueTotal(total time.Duration) string {
	minutes := int(total.Round(time.Minute) / time.Minute)
	hours := minutes / int(time.Hour/time.Minute)

	if hours == 0 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%d h %d min", hours, minutes%int(time.Hour/time.Minute))
}

// queueFooter describes the queue around the playing entry, such as "played 5 · up next 12".
//
// Parameters:
//   - count: how many entries the queue holds.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - string: the played and up next counts, or "" when the queue is empty.
func queueFooter(count, playing int) string {
	if count == 0 {
		return ""
	}

	played := max(playing, 0)
	upNext := count - played

	if playing >= 0 {
		upNext--
	}

	return "played " + thousands(played) + separator + "up next " + thousands(upNext)
}

// queueLength formats an entry's length, or nothing when it is unknown, as for a radio station.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the length, such as "6:05", or "".
func queueLength(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return clock(length)
}
