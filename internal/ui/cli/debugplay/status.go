// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debugplay

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// percent converts a 0 to 1 volume to a percentage.
const percent = 100

// statusLine describes the transport state on one line.
func statusLine(state *playback.State) string {
	var b strings.Builder

	fmt.Fprintf(
		&b,
		"%-7s %s / %s  vol %d%%",
		state.Status,
		clock(state.Position),
		clock(state.Duration),
		int(math.Round(state.Volume*percent)),
	)

	if state.Repeat != playback.RepeatOff {
		fmt.Fprintf(&b, "  repeat %s", state.Repeat)
	}

	if state.Shuffle {
		b.WriteString("  shuffle")
	}

	return b.String()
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
