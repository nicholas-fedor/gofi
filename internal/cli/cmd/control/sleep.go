// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// What the sleep command takes and says.
const (
	// sleepOff turns the timer off.
	sleepOff = "off"
	// sleepEnd sets the timer for the end of the track.
	sleepEnd = "end"
	// sleepTrackEndText describes a timer for the end of the track.
	sleepTrackEndText = "at the end of the track"
)

// errBadSleep is returned for a sleep argument that is no duration, end, or off.
var errBadSleep = errors.New("sleep takes a duration such as 30m or 1h30m, minutes such as 45, end, or off")

// setSleep sets the sleep timer from its one argument, or prints it with none.
//
// Parameters:
//   - ctx: bounds the calls.
//   - player: the running gofi.
//   - args: a duration, whole minutes, end, or off, or none.
//   - out: where the timer is printed.
//   - now: the time the timer is set or read at.
//
// Returns:
//   - error: a failure that includes the argument for one it cannot read, or the call failure.
func setSleep(ctx context.Context, player Player, args []string, out io.Writer, now time.Time) error {
	if len(args) == 0 {
		st, err := player.Status(ctx)
		if err != nil {
			return wrap("sleep", err)
		}

		timer := sleep.Timer{At: time.Time{}, TrackEnd: false}
		if st.Sleep != nil {
			timer = st.Sleep.Timer()
		}

		return output.Line(out, "sleep %s\n", sleepText(timer, now))
	}

	timer, err := parseSleep(args[0], now)
	if err != nil {
		return err
	}

	return wrap("sleep", player.SetSleep(ctx, timer))
}

// parseSleep reads a sleep argument.
//
// Parameters:
//   - arg: a duration such as 30m, whole minutes such as 45, end, or off.
//   - now: the time the timer is set at.
//
// Returns:
//   - sleep.Timer: the timer, or the zero one for off.
//   - error: a failure that includes the argument for anything else, or for a duration of no time.
func parseSleep(arg string, now time.Time) (sleep.Timer, error) {
	switch arg {
	case sleepOff:
		return sleep.Timer{At: time.Time{}, TrackEnd: false}, nil
	case sleepEnd:
		return sleep.Timer{At: time.Time{}, TrackEnd: true}, nil
	default:
	}

	wait, err := time.ParseDuration(arg)

	minutes, numErr := strconv.Atoi(arg)
	if numErr == nil {
		wait, err = time.Duration(minutes)*time.Minute, nil
	}

	if err != nil || wait <= 0 {
		return sleep.Timer{}, fmt.Errorf("%w: %q", errBadSleep, arg)
	}

	return sleep.In(now, wait), nil
}

// sleepText describes a sleep timer, such as in 24 min.
//
// Parameters:
//   - timer: the timer.
//   - now: the time to count from.
//
// Returns:
//   - string: in a time, at the end of the track, or off.
func sleepText(timer sleep.Timer, now time.Time) string {
	switch {
	case timer.TrackEnd:
		return sleepTrackEndText
	case timer.On():
		return "in " + format.Minutes(max(timer.Left(now), time.Second))
	default:
		return sleepOff
	}
}
