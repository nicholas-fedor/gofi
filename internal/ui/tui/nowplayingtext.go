// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Now playing view copy for where a track sits on its album, from the 120x36 design board.
const (
	// placeDisc comes before a track's disc on an album of several discs, as in disc 2.
	placeDisc = "disc "
	// placeTrack comes before a track's number on its disc, as in track 6.
	placeTrack = "track "
	// placeOf comes between a track's number and its disc's track count, as in track 6 of 11.
	placeOf = " of "
)

// trackPlace says where a track sits on its album, such as track 6 of 11. On an album of
// several discs the disc comes first, as in disc 2 · track 3 of 9, the way the album detail
// numbers such a track 2-3. The count is left out while it is not known, as in track 6.
//
// Parameters:
//   - item: the track.
//
// Returns:
//   - string: the place, or "" when neither the disc nor the number is known.
func trackPlace(item *playback.Item) string {
	disc, track := "", ""

	if item.Disc > 0 {
		disc = placeDisc + strconv.Itoa(item.Disc)
	}

	if item.Number > 0 {
		track = placeTrack + strconv.Itoa(item.Number)

		if item.TrackCount > 0 {
			track += placeOf + strconv.Itoa(item.TrackCount)
		}
	}

	return joinDetails(disc, track)
}

// nowViewSource names a track's source as the sidebar lists it, with a server's host after it,
// such as Navidrome · music.home.lan. A source the sidebar does not list shows its kind, such as
// Internet radio for a station.
//
// Parameters:
//   - lineup: the sources as the sidebar lists them.
//   - key: the key of the source, such as "navidrome:3".
//
// Returns:
//   - string: the source's display name, and its host when it has one.
func nowViewSource(lineup []menuEntry, key string) string {
	for i := range lineup {
		if lineup[i].key == key {
			return joinDetails(lineup[i].name, lineup[i].host)
		}
	}

	return sourceLabel(key)
}

// outputText describes the audio output, such as ALSA default · 44.1 kHz · float32. An output
// that cannot tell its backend shows its rate and format alone.
//
// Parameters:
//   - device: what the output plays through.
//
// Returns:
//   - string: the known parts joined by separator, or "" for the zero device.
func outputText(device audio.Device) string {
	return joinDetails(device.Backend, rateText(device.SampleRate), device.Format)
}
