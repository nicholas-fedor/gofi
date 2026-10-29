// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Queue text no board shows, for the counts of tracks and of live streams such as radio
// stations, which have no length.
const (
	// trackNoun follows the count of one track in the Queue panel's title.
	trackNoun = "track"
	// tracksNoun follows any other count of tracks.
	tracksNoun = "tracks"
	// stationNoun follows the count of one live entry in the Queue panel's title.
	stationNoun = "station"
	// stationsNoun follows any other count of live entries.
	stationsNoun = "stations"
)

// countText describes the queue for the panel title, such as "18 tracks · 1 h 38 min". Live
// entries have no length. They are counted apart as stations and left out of the total, as in
// "3 tracks · 17 min · 1 station" or "1 station".
//
// Parameters:
//   - entries: the queue.
//
// Returns:
//   - string: the counts and total time, or "" when the queue is empty.
func countText(entries []playback.Entry) string {
	var (
		total        time.Duration
		tracks, live int
	)

	for i := range entries {
		if stations.IsStation(&entries[i].Item) {
			live++

			continue
		}

		tracks++

		total += entries[i].Item.Duration
	}

	var parts []string

	if tracks > 0 {
		parts = append(parts, format.Count(tracks, trackNoun, tracksNoun)+style.Separator+totalText(total))
	}

	if live > 0 {
		parts = append(parts, format.Count(live, stationNoun, stationsNoun))
	}

	return strings.Join(parts, style.Separator)
}

// totalText formats a total time to the nearest minute, such as "1 h 38 min" or "38 min".
//
// Parameters:
//   - total: the total time.
//
// Returns:
//   - string: the formatted time.
func totalText(total time.Duration) string {
	minutes := int(total.Round(time.Minute) / time.Minute)
	hours := minutes / int(time.Hour/time.Minute)

	if hours == 0 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%d h %d min", hours, minutes%int(time.Hour/time.Minute))
}

// footerText describes the queue around the playing entry, such as "played 5 · up next 12".
//
// Parameters:
//   - count: how many entries the queue holds.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - string: the played and up next counts, or "" when the queue is empty.
func footerText(count, playing int) string {
	if count == 0 {
		return ""
	}

	played := max(playing, 0)
	upNext := count - played

	if playing >= 0 {
		upNext--
	}

	return "played " + format.Thousands(played) + style.Separator + "up next " + format.Thousands(upNext)
}

// lengthText formats an entry's length for the Queue view. A live entry shows live. Any other
// entry shows its length, or nothing when the length is unknown.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: player.LiveLength, "", or the length, such as "6:05".
func lengthText(item *playback.Item) string {
	switch {
	case stations.IsStation(item):
		return player.LiveLength
	case item.Duration <= 0:
		return ""
	default:
		return format.Clock(item.Duration)
	}
}
