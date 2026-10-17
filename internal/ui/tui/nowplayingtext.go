// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"math"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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

// Now playing view copy for the ReplayGain row, from the 120x36 design board, which reads
// album  −7.1 dB  (peak 0.98).
const (
	// gainGap is the blank cells between the parts of the ReplayGain row.
	gainGap = "  "
	// gainMinus comes before a gain below zero: the minus sign, U+2212, as the board writes it.
	gainMinus = "−"
	// gainPlus comes before a gain above zero.
	gainPlus = "+"
	// gainUnit follows the gain.
	gainUnit = " dB"
	// gainPeakOpen comes before the peak.
	gainPeakOpen = "(peak "
	// gainPeakClose follows the peak.
	gainPeakClose = ")"
	// gainLimited follows a gain the clip limit lowered.
	gainLimited = "limited"
	// gainTenths is how many steps a dB of gain shows in: one decimal place.
	gainTenths = 10
	// peakDecimals is how many decimal places the peak shows.
	peakDecimals = 2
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
	return joinDetails(device.Backend, format.Rate(device.SampleRate), device.Format)
}

// gainText describes the ReplayGain applied to the current track, such as
// album  −7.1 dB  (peak 0.98): the gain's source, the gain in dB to one decimal place, and the
// peak once it is known. A gain the clip limit lowered gets a note, · limited, which the view
// draws dimmer than the rest.
//
// Parameters:
//   - gain: the gain applied.
//
// Returns:
//   - value: the source, the gain and the peak.
//   - note: the limited note, or "" for a gain the clip limit left as it was.
//
//nolint:nonamedreturns // Same-type returns need names.
func gainText(gain playback.AppliedGain) (value, note string) {
	value = gain.Source.String() + gainGap + decibelText(gain.DB)

	if gain.Peak > 0 {
		value += gainGap + gainPeakOpen + strconv.FormatFloat(gain.Peak, 'f', peakDecimals, 64) + gainPeakClose
	}

	if gain.Limited {
		note = style.Separator + gainLimited
	}

	return value, note
}

// decibelText formats a gain to one decimal place, such as −7.1 dB or +3.2 dB, with the minus
// sign the board writes. A gain that rounds to zero reads 0.0 dB, with no sign.
//
// Parameters:
//   - db: the gain in dB.
//
// Returns:
//   - string: the gain.
func decibelText(db float64) string {
	tenths := math.Round(db * gainTenths)
	text := strconv.FormatFloat(math.Abs(tenths)/gainTenths, 'f', 1, 64) + gainUnit

	switch {
	case tenths < 0:
		return gainMinus + text
	case tenths > 0:
		return gainPlus + text
	default:
		return text
	}
}
