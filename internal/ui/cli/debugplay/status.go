// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debugplay

import (
	"fmt"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Status line text.
const (
	// percent converts a 0 to 1 volume to a percentage.
	percent = 100
	// loadingStatus takes the status's place while the current item opens.
	loadingStatus = "loading"
)

// statusLine describes the transport state on one line. While the current item opens, the
// status reads loading.
func statusLine(state *playback.State) string {
	status := state.Status.String()
	if state.Loading {
		status = loadingStatus
	}

	line := fmt.Sprintf(
		"%-7s %s / %s  vol %d%%",
		status,
		clock(state.Position),
		clock(state.Duration),
		int(math.Round(state.Volume*percent)),
	)

	if state.Repeat != playback.RepeatOff {
		line += fmt.Sprintf("  repeat %s", state.Repeat)
	}

	if state.Shuffle {
		line += "  shuffle"
	}

	return line
}

// clock formats d as m:ss, or h:mm:ss from one hour.
func clock(d time.Duration) string {
	hours := int(d / time.Hour)
	minutes := int(d / time.Minute % (time.Hour / time.Minute))
	seconds := int(d / time.Second % (time.Minute / time.Second))

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}

	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

// nextRepeat cycles off, all, one.
func nextRepeat(r playback.Repeat) playback.Repeat {
	switch r {
	case playback.RepeatOff:
		return playback.RepeatAll
	case playback.RepeatAll:
		return playback.RepeatOne
	case playback.RepeatOne:
		return playback.RepeatOff
	default:
		return playback.RepeatOff
	}
}
