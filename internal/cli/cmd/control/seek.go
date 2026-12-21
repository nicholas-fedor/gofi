// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package control

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// Clock positions.
const (
	// clockParts is the most colon-separated parts a clock position has, which are hours, minutes,
	// and seconds.
	clockParts = 3
	// clockBase is the number of seconds in a minute and minutes in an hour.
	clockBase = 60
)

// errBadPosition is returned for a seek position that does not parse.
var errBadPosition = errors.New("position must look like 1:30, 90, 1m30s, +10s, or -0:15")

// seek moves the position.
//
// Parameters:
//   - ctx: bounds the calls.
//   - player: the running gofi.
//   - arg: the position, absolute or relative.
//
// Returns:
//   - error: the position or call failure.
func seek(ctx context.Context, player Player, arg string) error {
	st, err := player.Status(ctx)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	target, err := parseSeek(arg, msDuration(st.PositionMs))
	if err != nil {
		return err
	}

	return wrap("seek", player.Seek(ctx, target))
}

// parseSeek returns the target of a seek argument. A leading + or - moves relative to the
// current position.
//
// Parameters:
//   - arg: the position, as m:ss, h:mm:ss, a Go duration, or whole seconds.
//   - current: the current position, for relative seeks.
//
// Returns:
//   - [time.Duration]: the target, from zero to the longest duration.
//   - error: a failure showing the accepted forms when the argument does not parse.
func parseSeek(arg string, current time.Duration) (time.Duration, error) {
	sign, body := 0, arg

	switch {
	case strings.HasPrefix(arg, "+"):
		sign, body = 1, arg[1:]
	case strings.HasPrefix(arg, "-"):
		sign, body = -1, arg[1:]
	default:
		// An absolute position.
	}

	offset, err := parsePosition(body)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", errBadPosition, arg)
	}

	if sign == 0 {
		return offset, nil
	}

	// A step forward past the longest duration stops there, and the player puts it at the end.
	if sign > 0 && offset > math.MaxInt64-current {
		return math.MaxInt64, nil
	}

	return max(current+time.Duration(sign)*offset, 0), nil
}

// parsePosition parses an unsigned position.
//
// Parameters:
//   - body: m:ss, h:mm:ss, a Go duration, or whole seconds.
//
// Returns:
//   - [time.Duration]: the position.
//   - error: the parse failure.
func parsePosition(body string) (time.Duration, error) {
	seconds, err := strconv.ParseUint(body, 10, 32)
	if err == nil {
		return time.Duration(seconds) * time.Second, nil
	}

	if strings.Contains(body, ":") {
		return parseClock(body)
	}

	pos, err := time.ParseDuration(body)
	if err != nil || pos < 0 {
		return 0, errBadPosition
	}

	return pos, nil
}

// parseClock parses a clock position.
//
// Parameters:
//   - body: m:ss or h:mm:ss.
//
// Returns:
//   - [time.Duration]: the position.
//   - error: a failure showing the accepted forms when body does not parse or is past the longest
//     Duration, about 292 years.
func parseClock(body string) (time.Duration, error) {
	parts := strings.Split(body, ":")
	if len(parts) > clockParts {
		return 0, errBadPosition
	}

	// Each part fits 32 bits, so the seconds of three fit 64 bits without wrapping.
	var total uint64

	for i, part := range parts {
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil || (i > 0 && value >= clockBase) {
			return 0, errBadPosition
		}

		total = total*clockBase + value
	}

	position, ok := audio.FrameTime(int64(total), 1)
	if !ok {
		return 0, errBadPosition
	}

	return position, nil
}
