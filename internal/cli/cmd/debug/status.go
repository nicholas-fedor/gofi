// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"fmt"
	"math"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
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
		format.Clock(state.Position),
		format.Clock(state.Duration),
		int(math.Round(state.Volume*percent)),
	)

	if state.Repeat != queue.RepeatOff {
		line += fmt.Sprintf("  repeat %s", state.Repeat)
	}

	if state.Shuffle {
		line += "  shuffle"
	}

	return line
}

// nextRepeat cycles off, all, one.
func nextRepeat(r queue.Repeat) queue.Repeat {
	switch r {
	case queue.RepeatOff:
		return queue.RepeatAll
	case queue.RepeatAll:
		return queue.RepeatOne
	case queue.RepeatOne:
		return queue.RepeatOff
	default:
		return queue.RepeatOff
	}
}
