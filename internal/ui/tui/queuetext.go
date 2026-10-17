// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Queue text no board shows, for a live stream such as a radio station, which has no length.
const (
	// liveLength takes the place of a live entry's length in the lists that show lengths.
	liveLength = "live"
	// trackNoun follows the count of one track in the Queue panel's title.
	trackNoun = "track"
	// tracksNoun follows any other count of tracks.
	tracksNoun = "tracks"
	// stationNoun follows the count of one live entry in the Queue panel's title.
	stationNoun = "station"
	// stationsNoun follows any other count of live entries.
	stationsNoun = "stations"
)

// queueCount describes the queue for the panel title, such as "18 tracks · 1 h 38 min". Live
// entries, which have no length, are counted apart as stations and left out of the total, as in
// "3 tracks · 17 min · 1 station" or "1 station".
//
// Parameters:
//   - entries: the queue.
//
// Returns:
//   - string: the counts and total time, or "" when the queue is empty.
func queueCount(entries []playback.Entry) string {
	var (
		total            time.Duration
		tracks, stations int
	)

	for i := range entries {
		if isLive(&entries[i].Item) {
			stations++

			continue
		}

		tracks++

		total += entries[i].Item.Duration
	}

	var parts []string

	if tracks > 0 {
		parts = append(parts, format.Count(tracks, trackNoun, tracksNoun)+style.Separator+queueTotal(total))
	}

	if stations > 0 {
		parts = append(parts, format.Count(stations, stationNoun, stationsNoun))
	}

	return strings.Join(parts, style.Separator)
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

	return "played " + format.Thousands(played) + style.Separator + "up next " + format.Thousands(upNext)
}

// queueLength formats an entry's length for the Queue view: live for a live entry, nothing when
// the length is unknown, and the length otherwise.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: liveLength, "", or the length, such as "6:05".
func queueLength(item *playback.Item) string {
	switch {
	case isLive(item):
		return liveLength
	case item.Duration <= 0:
		return ""
	default:
		return format.Clock(item.Duration)
	}
}

// entryLength formats an entry's length for the up next lists: live for a live entry, and the
// length otherwise, 0:00 when it is unknown.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - string: liveLength, or the length, such as "6:05".
func entryLength(item *playback.Item) string {
	if isLive(item) {
		return liveLength
	}

	return format.Clock(item.Duration)
}

// isLive reports whether an entry is a live stream, such as a radio station, which has no length.
//
// Parameters:
//   - item: the entry's item.
//
// Returns:
//   - bool: whether the item comes from internet radio.
func isLive(item *playback.Item) bool {
	return item.Source == sources.RadioKey
}
